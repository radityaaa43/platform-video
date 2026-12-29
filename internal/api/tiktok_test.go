package api_test

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Ticket #34: until the TikTok Direct Post audit passes, a due Publication Intent of a TikTok account becomes an upload-ready
// package the Publisher downloads, and the intent is published only when the Publisher records manual proof (post link and time).
// Everything is driven through the HTTP API and the publish worker; no TikTok call exists.

const (
	tiktokLink = "https://www.tiktok.com/@lumbung.oat/video/7300000000000000001"
	postedAt   = "2026-12-14T08:45:00Z" // before the API's clock (09:00Z)
)

type proofJSON struct {
	PostLink   string `json:"postLink"`
	PostedAt   string `json:"postedAt"`
	RecordedAt string `json:"recordedAt"`
}

func (b *browser) uploadPackage(brandID, intentID int64) int {
	b.e.t.Helper()
	return b.do("GET", fmt.Sprintf("/api/v1/brands/%d/publication-intents/%d/upload-package", brandID, intentID), nil, nil)
}

func (b *browser) recordProof(brandID, intentID int64, link, at string) (intentJSON, int) {
	b.e.t.Helper()
	var i intentJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-intents/%d/upload-proofs", brandID, intentID), map[string]any{"postLink": link, "postedAt": at}, &i)
	return i, st
}

// unzip reads an upload package into its files.
func unzip(t *testing.T, body string) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[zf.Name] = string(b)
	}
	return files
}

// tiktokScheduled approves the Variant's TikTok package and schedules it at sendTime.
func (f *publishFixture) tiktokScheduled(v versionJSON) intentJSON {
	f.e.t.Helper()
	f.passVariant(v)
	var p packageJSON
	for _, c := range f.other.mustPackages(f, v) {
		if c.Account.ID == f.tiktok.ID {
			p = c
		}
	}
	if p.ID == 0 {
		f.e.t.Fatalf("no TikTok package for version %d", v.ID)
	}
	if _, st := f.other.editPackage(f.brandID, p.ID, edit("Serum lembap. "+claimText, []int64{f.claimID}, 1500)); st != http.StatusOK {
		f.e.t.Fatalf("edit: status %d, %s", st, f.other.body)
	}
	if _, st := f.other.submitPackage(f.brandID, p.ID); st != http.StatusOK {
		f.e.t.Fatalf("submit: status %d, %s", st, f.other.body)
	}
	if _, st := f.approvers[0].decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
		f.e.t.Fatalf("approve: status %d, %s", st, f.approvers[0].body)
	}
	i, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-14T17:00", "Asia/Jakarta")
	if st != http.StatusCreated || i.Account.Channel != "tiktok" || i.Status != "scheduled" {
		f.e.t.Fatalf("schedule: status %d, %+v, %s", st, i, f.publisher.body)
	}
	return i
}

func TestTikTokDueIntentBecomesUploadReadyAndOnlyManualProofPublishesIt(t *testing.T) {
	f := newPublishFixture(t)
	i := f.tiktokScheduled(f.vs[0])
	f.clock.set(sendTime.Add(-time.Minute))
	f.startWorker()

	// Nothing to download or prove before the intent is due.
	f.stays(i.ID, "scheduled")
	if st := f.publisher.uploadPackage(f.brandID, i.ID); st != http.StatusConflict || !strings.Contains(f.publisher.body, "not_upload_ready") {
		t.Errorf("download of a scheduled intent: status %d, %s", st, f.publisher.body)
	}
	if _, st := f.publisher.recordProof(f.brandID, i.ID, tiktokLink, postedAt); st != http.StatusConflict {
		t.Errorf("proof for a scheduled intent: status %d, want 409", st)
	}

	f.clock.set(sendTime)
	got := f.waitFor(i.ID, "upload_ready")
	if f.reels.Total() != 0 || got.ExternalPostID != "" || len(got.Attempts) != 1 || got.Attempts[0].Outcome != "accepted" {
		t.Fatalf("upload ready: %+v, %d Instagram posts", got, f.reels.Total())
	}
	f.stays(i.ID, "upload_ready") // the worker never turns it into a published post on its own
	for _, action := range []string{"publication_intent.send_started", "publication_intent.upload_ready"} {
		if n := f.e.auditActions(f.brandID, action); len(n) != 1 {
			t.Errorf("%s is audited once: %v", action, n)
		}
	}

	// The package: video, caption, label instructions and a reminder, for the Publisher and the Account Manager only.
	if st := f.publisher.uploadPackage(f.brandID, i.ID); st != http.StatusOK || f.publisher.header.Get("Content-Type") != "application/zip" {
		t.Fatalf("download: status %d, %s", st, f.publisher.header.Get("Content-Type"))
	}
	files := unzip(t, f.publisher.body)
	if len(files["video.mp4"]) == 0 || files["caption.txt"] != "Serum lembap. "+claimText {
		t.Errorf("package files: video %d bytes, caption %q", len(files["video.mp4"]), files["caption.txt"])
	}
	if !strings.Contains(files["instructions.txt"], "AI") || !strings.Contains(files["instructions.txt"], "1,5") || len(files) != 4 {
		t.Errorf("instructions (label and cover) are missing: %v", files["instructions.txt"])
	}
	// The SRT of the Video Version is in the package and the instructions name it.
	if st, srt := f.get(f.publisher, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/subtitles.srt", f.brandID, f.e.count(`SELECT video_version_id FROM publication_packages WHERE id = $1`, i.PackageID))); st != http.StatusOK ||
		files["video.srt"] != string(srt) || !strings.Contains(files["instructions.txt"], "video.srt") {
		t.Errorf("SRT: status %d, in the package %q, instructions %q", st, files["video.srt"], files["instructions.txt"])
	}
	// A Video Version from before the SRT existed still makes a package, without the file or a word about it.
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE video_versions SET srt_uri = ''`); err != nil {
		t.Fatal(err)
	}
	if st := f.publisher.uploadPackage(f.brandID, i.ID); st != http.StatusOK {
		t.Fatalf("download without an SRT: status %d, %s", st, f.publisher.body)
	}
	if old := unzip(t, f.publisher.body); len(old) != 3 || len(old["video.mp4"]) == 0 || strings.Contains(old["instructions.txt"], "srt") {
		t.Errorf("package without an SRT: %d files, instructions %q", len(old), old["instructions.txt"])
	}
	if st := f.manager.uploadPackage(f.brandID, i.ID); st != http.StatusOK {
		t.Errorf("Account Manager downloads: status %d", st)
	}
	for name, who := range map[string]*browser{"Editor": f.other, "Brand Approver": f.approvers[0], "Client Viewer": f.viewer} {
		if st := who.uploadPackage(f.brandID, i.ID); st != http.StatusForbidden {
			t.Errorf("%s downloads: status %d, want 403", name, st)
		}
		if _, st := who.recordProof(f.brandID, i.ID, tiktokLink, postedAt); st != http.StatusForbidden {
			t.Errorf("%s records proof: status %d, want 403", name, st)
		}
	}

	// A person of another Brand finds neither the package nor the proof endpoint: the intent does not exist for them.
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "publisher")
	selected := defaultMandate(1)
	selected.PublisherIDs = []int64{f.e.userID("stranger@teh.test")}
	if _, st := f.e.joined(f.admin, other.ID, "am@teh.test", "account_manager").putMandate(other.ID, selected); st != http.StatusOK {
		t.Fatalf("select the stranger as Publisher of Brand 2: status %d", st)
	}
	for _, brandID := range []int64{f.brandID, other.ID} {
		if st := stranger.uploadPackage(brandID, i.ID); st != http.StatusNotFound {
			t.Errorf("stranger downloads through Brand %d: status %d, want 404", brandID, st)
		}
		if _, st := stranger.recordProof(brandID, i.ID, tiktokLink, postedAt); st != http.StatusNotFound {
			t.Errorf("stranger records proof through Brand %d: status %d, want 404", brandID, st)
		}
	}

	// Proof is a TikTok link and a time that is not in the future.
	for name, c := range map[string]struct{ link, at string }{
		"no link": {"", postedAt}, "not https": {"http://www.tiktok.com/@a/video/1", postedAt}, "another site": {"https://example.com/@a/video/1", postedAt},
		"a look-alike host": {"https://nottiktok.com/@a/video/1", postedAt}, "no time": {tiktokLink, ""}, "not a time": {tiktokLink, "kemarin"},
		"in the future": {tiktokLink, "2026-12-14T10:00:00Z"},
	} {
		if _, st := f.publisher.recordProof(f.brandID, i.ID, c.link, c.at); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if got := f.intent(i.ID); got.Status != "upload_ready" {
		t.Fatalf("a refused proof changed the intent: %+v", got)
	}

	done, st := f.publisher.recordProof(f.brandID, i.ID, tiktokLink, postedAt)
	if st != http.StatusCreated || done.Status != "published" || done.ExternalPostID != tiktokLink || done.PublishedAt != postedAt ||
		done.ManualProof == nil || done.ManualProof.PostLink != tiktokLink || done.ManualProof.PostedAt != postedAt {
		t.Fatalf("proof: status %d, %+v, %s", st, done, f.publisher.body)
	}
	if got := f.e.auditActions(f.brandID, "manual_upload_proof.recorded"); len(got) != 1 {
		t.Errorf("the proof is audited once: %v", got)
	}
	if _, st := f.publisher.recordProof(f.brandID, i.ID, tiktokLink, postedAt); st != http.StatusConflict || !strings.Contains(f.publisher.body, "not_upload_ready") {
		t.Errorf("a second proof: status %d, %s", st, f.publisher.body)
	}
	if n := f.e.count(`SELECT count(*) FROM manual_upload_proofs WHERE intent_id = $1`, i.ID); n != 1 {
		t.Errorf("%d proofs, want 1", n)
	}
}

func TestAnAPIIntentTakesNoManualProofAndOnlyManualIntentsCarryOne(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	f.startWorker()
	got := f.waitFor(i.ID, "published")
	if got.ManualProof != nil {
		t.Errorf("an API post carries a manual proof: %+v", got.ManualProof)
	}
	if _, st := f.publisher.recordProof(f.brandID, i.ID, tiktokLink, postedAt); st != http.StatusConflict {
		t.Errorf("proof for an API post: status %d, want 409", st)
	}
	if st := f.publisher.uploadPackage(f.brandID, i.ID); st != http.StatusConflict {
		t.Errorf("upload package of an API post: status %d, want 409", st)
	}
	if n := f.e.count(`SELECT count(*) FROM manual_upload_proofs`); n != 0 {
		t.Errorf("%d proofs for an API post", n)
	}
}

func TestUploadReadyPackageIsRevalidatedBeforeItIsHandedOver(t *testing.T) {
	f := newPublishFixture(t)
	i := f.tiktokScheduled(f.vs[0])
	if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	f.startWorker()
	held := f.waitFor(i.ID, "held") // the worker revalidates before it marks the package upload-ready
	if r := held.reasons(); len(r) != 1 || r[0] != "claim_revoked" {
		t.Errorf("hold reasons: %v", r)
	}
	if st := f.publisher.uploadPackage(f.brandID, i.ID); st != http.StatusConflict {
		t.Errorf("download of a held intent: status %d, want 409", st)
	}

}

func TestAClaimRevokedAfterUploadReadyHoldsThePackage(t *testing.T) {
	f := newPublishFixture(t)
	i := f.tiktokScheduled(f.vs[0])
	f.startWorker()
	f.waitFor(i.ID, "upload_ready")
	if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	// Nothing was posted, so the package is held (no Takedown Task) and the Publisher can schedule it again.
	held := f.intent(i.ID)
	if r := held.reasons(); held.Status != "held" || len(r) != 1 || r[0] != "claim_revoked" || len(held.Takedowns) != 0 {
		t.Fatalf("after the revocation: %+v", held)
	}
	if st := f.publisher.uploadPackage(f.brandID, i.ID); st != http.StatusConflict || !strings.Contains(f.publisher.body, "not_upload_ready") {
		t.Errorf("download of a held package: status %d, %s", st, f.publisher.body)
	}
}

func TestTheHandOverRevalidatesEvenBeforeTheSweepHasHeldThePackage(t *testing.T) {
	f := newPublishFixture(t)
	i := f.tiktokScheduled(f.vs[0])
	f.startWorker()
	f.waitFor(i.ID, "upload_ready")
	// The worker's once-a-second sweep would hold the package first in a slow (parallel) run.
	if err := f.worker.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	// A claim that lapsed (it ended before the API clock) was not revoked through the API, so no sweep has run yet.
	if n := f.e.exec(`UPDATE approved_claims SET revoked_at = '2026-12-01T00:00:00Z', revoked_by = (SELECT min(id) FROM users) WHERE id = $1`, f.claimID); n != 1 {
		t.Fatalf("%d claims revoked", n)
	}
	if st := f.publisher.uploadPackage(f.brandID, i.ID); st != http.StatusConflict || !strings.Contains(f.publisher.body, "revalidation_failed") {
		t.Errorf("download after the claim lapsed: status %d, %s", st, f.publisher.body)
	}
}

func TestAManualSendThatLostItsAnswerNeedsNoReconciliation(t *testing.T) {
	f := newPublishFixture(t)
	i := f.tiktokScheduled(f.vs[0])
	// A crash left an attempt open. A manual adapter calls no channel, so nothing reached one: the send goes on.
	if n := f.e.exec(`INSERT INTO publication_attempts (brand_id, intent_id, attempt, operation_id) VALUES ($1, $2, 1, $3)`, f.brandID, i.ID, i.OperationID); n != 1 {
		t.Fatalf("%d attempts written", n)
	}
	f.startWorker()
	got := f.waitFor(i.ID, "upload_ready")
	if o := got.outcomes(); len(o) != 2 || o[0] != "refused" || o[1] != "accepted" {
		t.Errorf("attempt outcomes: %v", o)
	}
}
