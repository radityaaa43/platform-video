package production

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/db/migrations"
	"github.com/radityaaa43/platform-video/internal/provider"
)

func newService(t *testing.T) *Service {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is required: tests run against real PostgreSQL (see .env.example)")
	}
	ctx := context.Background()
	if err := migrations.Up(ctx, url); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE take_qc_checks, takes, render_job_attempts, render_jobs RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return &Service{Pool: pool, MediaDir: t.TempDir()}
}

var speech = provider.Speech{VoiceID: "v1", Model: "m1", Language: "id", Text: "Halo, lipstik ini ringan dan tahan lama."}

const usd5 = 5_000_000

// approvedAudioTake makes a succeeded voice job whose Take passed pronunciation QC.
func approvedAudioTake(t *testing.T, s *Service) int64 {
	t.Helper()
	ctx := context.Background()
	fake := &provider.Fake{}
	job, err := s.EnqueueVoice(ctx, "voice-ok", fake, false, usd5, speech)
	if err != nil {
		t.Fatal(err)
	}
	if job, err = s.RunVoice(ctx, job.ID, fake); err != nil || job.Status != "succeeded" {
		t.Fatalf("voice job: %v %s", err, job.Status)
	}
	take, err := s.q().GetTakeByRenderJob(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordQC(ctx, take.ID, "pronunciation", "PASS", "tester", ""); err != nil {
		t.Fatal(err)
	}
	return take.ID
}

func image(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "character.png")
	if err := os.WriteFile(p, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVoiceJobRecordsTakeAndCostOnce(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	job, err := s.EnqueueVoice(ctx, "op-1", fake, false, usd5, speech)
	if err != nil {
		t.Fatal(err)
	}
	if job, err = s.RunVoice(ctx, job.ID, fake); err != nil {
		t.Fatal(err)
	}
	if job.Status != "succeeded" || job.ActualCostMicros.Int64 != fake.EstimateVoiceMicros(speech) {
		t.Fatalf("got %s cost %v", job.Status, job.ActualCostMicros)
	}
	take, err := s.q().GetTakeByRenderJob(ctx, job.ID)
	if err != nil || take.Kind != "audio" || take.DurationMs <= 0 {
		t.Fatalf("take %+v err %v", take, err)
	}
	if _, err := s.RunVoice(ctx, job.ID, fake); err != nil || fake.Calls() != 1 {
		t.Fatalf("rerun submitted again: calls=%d err=%v", fake.Calls(), err)
	}
}

func TestSameOperationIDIsIdempotent(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	a, err := s.EnqueueVoice(ctx, "op-1", fake, false, usd5, speech)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.EnqueueVoice(ctx, "op-1", fake, false, usd5, speech)
	if err != nil || a.ID != b.ID {
		t.Fatalf("same input should return the same job: %d %d %v", a.ID, b.ID, err)
	}
	other := speech
	other.Text = "Teks lain."
	if _, err := s.EnqueueVoice(ctx, "op-1", fake, false, usd5, other); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("want ErrOperationConflict, got %v", err)
	}
	if _, err := s.EnqueueVoice(ctx, "bad id/with space", fake, false, usd5, speech); !errors.Is(err, ErrInvalidOperationID) {
		t.Fatalf("want ErrInvalidOperationID, got %v", err)
	}
}

func TestConcurrentRunsSubmitOnce(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	job, err := s.EnqueueVoice(ctx, "op-1", fake, false, usd5, speech)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := s.RunVoice(ctx, job.ID, fake); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if fake.Calls() != 1 {
		t.Fatalf("want 1 provider call, got %d", fake.Calls())
	}
}

func TestEstimateAboveMaxCostNeverSubmits(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	job, err := s.EnqueueVoice(ctx, "op-1", fake, true, 1, speech) // cap of 1 micro-USD
	if err != nil {
		t.Fatal(err)
	}
	if job, err = s.RunVoice(ctx, job.ID, fake); err != nil {
		t.Fatal(err)
	}
	if job.Status != "awaiting_budget_override" || fake.Calls() != 0 {
		t.Fatalf("status %s calls %d", job.Status, fake.Calls())
	}
}

func TestTimeoutAfterSubmitWaitsForReconciliation(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{Mode: provider.FakeAmbiguous}
	job, err := s.EnqueueVoice(ctx, "op-1", fake, false, usd5, speech)
	if err != nil {
		t.Fatal(err)
	}
	if job, err = s.RunVoice(ctx, job.ID, fake); err != nil {
		t.Fatal(err)
	}
	if job.Status != "needs_reconciliation" {
		t.Fatalf("status %s", job.Status)
	}
	fake.Mode = provider.FakeOK
	if job, err = s.RunVoice(ctx, job.ID, fake); err != nil || job.Status != "needs_reconciliation" || fake.Calls() != 1 {
		t.Fatalf("retried blindly: status %s calls %d err %v", job.Status, fake.Calls(), err)
	}
	cost := int64(1234)
	if job, err = s.ResolveFailed(ctx, job.ID, &cost, "vendor history shows a charge, no usable audio"); err != nil {
		t.Fatal(err)
	}
	if job.Status != "failed" || job.ActualCostMicros.Int64 != cost {
		t.Fatalf("status %s cost %v", job.Status, job.ActualCostMicros)
	}
}

func TestRejectedSubmitFails(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{Mode: provider.FakeReject}
	job, err := s.EnqueueVoice(ctx, "op-1", fake, false, usd5, speech)
	if err != nil {
		t.Fatal(err)
	}
	if job, _ = s.RunVoice(ctx, job.ID, fake); job.Status != "failed" || job.ActualCostMicros.Valid {
		t.Fatalf("status %s cost %v", job.Status, job.ActualCostMicros)
	}
}

func TestTalkingVideoRequiresApprovedAudio(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	voice, err := s.EnqueueVoice(ctx, "voice-1", fake, false, usd5, speech)
	if err != nil {
		t.Fatal(err)
	}
	voice, _ = s.RunVoice(ctx, voice.ID, fake)
	take, _ := s.q().GetTakeByRenderJob(ctx, voice.ID)
	img := image(t)

	if _, err := s.EnqueueTalking(ctx, "talk-1", fake, false, usd5, take.ID, img); !errors.Is(err, ErrAudioNotApproved) {
		t.Fatalf("no QC: want ErrAudioNotApproved, got %v", err)
	}
	if err := s.RecordQC(ctx, take.ID, "pronunciation", "FAIL", "tester", "salah lafal"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnqueueTalking(ctx, "talk-1", fake, false, usd5, take.ID, img); !errors.Is(err, ErrAudioNotApproved) {
		t.Fatalf("QC FAIL: want ErrAudioNotApproved, got %v", err)
	}
	if _, err := s.EnqueueTalking(ctx, "talk-1", fake, false, usd5, 9999, img); !errors.Is(err, ErrAudioNotApproved) {
		t.Fatalf("missing take: want ErrAudioNotApproved, got %v", err)
	}
	if _, err := s.EnqueueTalking(ctx, "talk-2", fake, false, usd5, approvedAudioTake(t, s), img); err != nil {
		t.Fatalf("approved audio: %v", err)
	}
}

func TestTalkingVideoEndToEnd(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	audio := approvedAudioTake(t, s)
	job, err := s.EnqueueTalking(ctx, "talk-1", fake, false, usd5, audio, image(t))
	if err != nil {
		t.Fatal(err)
	}
	if job, err = s.SubmitTalking(ctx, job.ID, fake); err != nil || job.Status != "pending_provider" {
		t.Fatalf("submit: %s %v", job.Status, err)
	}
	if job, err = s.PollTalking(ctx, job.ID, fake); err != nil || job.Status != "succeeded" {
		t.Fatalf("poll: %s %v", job.Status, err)
	}
	take, err := s.q().GetTakeByRenderJob(ctx, job.ID)
	if err != nil || take.Kind != "video" {
		t.Fatalf("take %+v %v", take, err)
	}
}

func TestDuplicateCompletionChargesOnce(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	job, err := s.EnqueueTalking(ctx, "talk-1", fake, false, usd5, approvedAudioTake(t, s), image(t))
	if err != nil {
		t.Fatal(err)
	}
	if job, err = s.SubmitTalking(ctx, job.ID, fake); err != nil {
		t.Fatal(err)
	}
	// The same callback delivered twice, the second with different numbers.
	if _, err := s.Complete(ctx, job.ID, "video", ".mp4", []byte("v1"), 4000, 400_000, "estimate"); err != nil {
		t.Fatal(err)
	}
	job, err = s.Complete(ctx, job.ID, "video", ".mp4", []byte("v2"), 9000, 900_000, "estimate")
	if err != nil {
		t.Fatal(err)
	}
	take, _ := s.q().GetTakeByRenderJob(ctx, job.ID)
	if job.ActualCostMicros.Int64 != 400_000 || take.DurationMs != 4000 {
		t.Fatalf("cost %v take duration %d", job.ActualCostMicros, take.DurationMs)
	}
	if job, _ = s.PollTalking(ctx, job.ID, fake); job.Status != "succeeded" {
		t.Fatalf("late poll moved a terminal job to %s", job.Status)
	}
}

func TestReportIncludesUnfinishedJobs(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	approvedAudioTake(t, s)                                                            // finished, with a Take and QC
	if _, err := s.EnqueueVoice(ctx, "op-capped", fake, true, 1, speech); err != nil { // never submitted: NULL latency, cost, Take
		t.Fatal(err)
	}
	rows, err := s.q().ReportRenderJobs(ctx)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows %d err %v", len(rows), err)
	}
	if rows[0].Qc != "pronunciation:PASS" || rows[1].Status != "awaiting_budget_override" || rows[1].TakeID.Valid {
		t.Fatalf("report %+v", rows)
	}
}

func TestAmbiguousTalkingSubmitReconcilesWithoutSecondGeneration(t *testing.T) {
	s, ctx, fake := newService(t), context.Background(), &provider.Fake{}
	audio := approvedAudioTake(t, s)
	fake.Mode = provider.FakeAmbiguous
	job, err := s.EnqueueTalking(ctx, "talk-1", fake, false, usd5, audio, image(t))
	if err != nil {
		t.Fatal(err)
	}
	if job, err = s.SubmitTalking(ctx, job.ID, fake); err != nil || job.Status != "needs_reconciliation" {
		t.Fatalf("submit: %s %v", job.Status, err)
	}
	fake.Mode = provider.FakeOK
	if job, _ = s.SubmitTalking(ctx, job.ID, fake); job.Status != "needs_reconciliation" {
		t.Fatalf("resubmitted: %s", job.Status)
	}
	// Operator finds the vendor job (e.g. in the HeyGen dashboard) and attaches it.
	if job, err = s.AttachExternalID(ctx, job.ID, "fake-video-1"); err != nil {
		t.Fatal(err)
	}
	if job, err = s.PollTalking(ctx, job.ID, fake); err != nil || job.Status != "succeeded" {
		t.Fatalf("poll: %s %v", job.Status, err)
	}
	if fake.Generations() != 1 {
		t.Fatalf("want 1 video generation, got %d", fake.Generations())
	}
}
