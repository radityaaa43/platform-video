package api_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/assembly"
)

type videoVersionJSON struct {
	ID         int64  `json:"id"`
	Version    int    `json:"version"`
	Checksum   string `json:"checksum"`
	SizeBytes  int64  `json:"sizeBytes"`
	DurationMs int64  `json:"durationMs"`
	Manifest   assembly.Manifest
	Origin     string `json:"origin"`
	PosterURL  string `json:"posterUrl"`
	SRTURL     string `json:"srtUrl"`
	PurgeState string `json:"purgeState"`
	PurgedAt   string `json:"purgedAt"`
	PurgedBy   string `json:"purgedBy"`
	// PurgeDeadline is 7 days after the first Post of the Video Version went live; empty while none is live.
	PurgeDeadline string `json:"purgeDeadline"`
	// Packageable is true only after a Final Video QC PASS.
	Packageable bool `json:"packageable"`
	// QCHeld are the aspects Automated QC could not verify, which an unreviewed version waits on a QC Reviewer for.
	QCHeld []string `json:"qcHeld"`
	QC     *struct {
		Kind           string            `json:"kind"`
		Result         string            `json:"result"`
		Reviewer       string            `json:"reviewer"`
		MandateVersion int               `json:"mandateVersion"`
		Aspects        map[string]string `json:"aspects"`
		Reasons        map[string]string `json:"reasons"`
		Notes          string            `json:"notes"`
	} `json:"qc"`
	External *struct {
		Assets []struct {
			Label   string `json:"label"`
			License string `json:"license"`
		} `json:"assets"`
		Claims []struct {
			ID   int64  `json:"id"`
			Text string `json:"text"`
		} `json:"claims"`
		Width, Height int
	} `json:"external"`
}

type videoView struct {
	Video *struct {
		Versions   []videoVersionJSON `json:"versions"`
		Assembling bool               `json:"assembling"`
		Pending    bool               `json:"pending"`
		CanRetry   bool               `json:"canRetry"`
		CanFinish  bool               `json:"canFinish"`
		Failure    *struct {
			Code   string `json:"code"`
			TakeID int64  `json:"takeId"`
		} `json:"failure"`
	} `json:"video"`
}

func (f *qcFixture) video(who *browser, versionID int64) videoView {
	f.e.t.Helper()
	var out videoView
	if _, st := who.storyboard(f.brandID, versionID); st != http.StatusOK {
		f.e.t.Fatalf("storyboard: status %d", st)
	}
	if err := json.Unmarshal([]byte(who.body), &out); err != nil {
		f.e.t.Fatal(err)
	}
	return out
}

// waitForVideoVersions waits until the Variant's page lists n Video Versions and nothing is assembling.
func (f *qcFixture) waitForVideoVersions(versionID int64, n int) []videoVersionJSON {
	f.e.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		if v := f.video(f.other, versionID); v.Video != nil && len(v.Video.Versions) == n && !v.Video.Assembling {
			return v.Video.Versions
		}
		if time.Now().After(deadline) {
			f.e.t.Fatalf("version %d: no %d Video Versions in time: %s", versionID, n, f.other.body)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// pass reviews a Take as the QC Reviewer, judging lip-sync too when the Take is of a Talking Shot.
func (f *qcFixture) pass(takeID int64) {
	f.e.t.Helper()
	aspects := passAll()
	for _, q := range f.videos {
		if q.ID == takeID && q.Talking {
			aspects = passTalking()
		}
	}
	if _, st := f.qc.reviewTake(f.brandID, takeID, aspects); st != http.StatusCreated {
		f.e.t.Fatalf("review Take %d: status %d, %s", takeID, st, f.qc.body)
	}
}

// takesOf lists the video Take IDs of every Shot of a Variant, in storyboard order.
func (f *qcFixture) takesOf(v versionJSON) [][]int64 {
	f.e.t.Helper()
	all := f.takes(f.other, v).Production.Takes
	out := make([][]int64, len(v.Shots))
	for i, sh := range v.Shots {
		for _, t := range all {
			if t.ShotID == sh.ID && t.Kind == "video" {
				out[i] = append(out[i], t.ID)
			}
		}
		if len(out[i]) == 0 {
			f.e.t.Fatalf("Shot %d has no video Take", sh.ID)
		}
	}
	return out
}

func (f *qcFixture) get(who *browser, path string) (int, []byte) {
	f.e.t.Helper()
	st := who.do("GET", path, nil, nil)
	return st, []byte(who.body)
}

func probeFile(t *testing.T, data []byte) assembly.Info {
	t.Helper()
	path := filepath.Join(t.TempDir(), "video.mp4")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := assembly.Probe(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// ebur128 measures the integrated loudness (LUFS) and true peak (dBTP) of a file's audio with FFmpeg's EBU R128 meter, which
// is not the loudnorm filter assembly normalizes with.
func ebur128(t *testing.T, data []byte) (lufs, peak float64) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "video.mp4")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-nostats", "-i", path, "-map", "0:a:0", "-af", "ebur128=peak=true", "-f", "null", "-").CombinedOutput()
	if err != nil {
		t.Fatalf("ebur128: %v: %s", err, out)
	}
	summary := string(out[bytes.LastIndex(out, []byte("Summary:"))+1:])
	i := regexp.MustCompile(`I:\s+(\S+) LUFS`).FindStringSubmatch(summary)
	p := regexp.MustCompile(`Peak:\s+(\S+) dBFS`).FindStringSubmatch(summary)
	if i == nil || p == nil {
		t.Fatalf("ebur128 summary: %s", summary)
	}
	lufs, _ = strconv.ParseFloat(i[1], 64)
	peak, _ = strconv.ParseFloat(p[1], 64)
	return lufs, peak
}

func TestAssemblyStartsByItselfWhenTheLastSelectedTakeIsSetAndTheVideoIsTheMasterFormat(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	takes := f.takesOf(v)
	for i, ids := range takes {
		for _, id := range ids {
			f.pass(id)
		}
		if i < len(takes)-1 {
			if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
				t.Fatalf("select: status %d, %s", st, f.other.body)
			}
		}
	}
	// One Shot still has no Selected Take: nothing is assembled, and nothing is being.
	time.Sleep(300 * time.Millisecond)
	if got := f.video(f.other, v.ID); got.Video == nil || len(got.Video.Versions) != 0 || got.Video.Assembling {
		t.Fatalf("before the last Selected Take: %+v", got.Video)
	}
	versionsBefore := f.e.count(`SELECT count(*) FROM storyboard_versions`)

	last := len(takes) - 1
	if st := f.other.selectTake(f.brandID, v.ID, v.Shots[last].ID, takes[last][0]); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	vv := f.waitForVideoVersions(v.ID, 1)[0]
	if vv.Version != 1 {
		t.Errorf("version %d, want 1", vv.Version)
	}

	// The manifest names each Selected Take, the audio, the subtitles and the actual durations.
	m := vv.Manifest
	if len(m.Shots) != len(v.Shots) || m.Format.Width != 1080 || m.Format.Height != 1920 || m.Format.FPS != 30 || m.Subtitles.Cues == 0 || m.DurationMs <= 0 {
		t.Errorf("manifest %+v", m)
	}
	var spoken int
	for i, sh := range m.Shots {
		if sh.ShotID != v.Shots[i].ID || sh.SelectedTakeID != takes[i][0] || sh.ActualDurationMs <= 0 || sh.TargetDurationMs != 6000 || sh.Audio.Source == "" {
			t.Errorf("manifest Shot %d: %+v", i, sh)
		}
		if sh.Audio.Source == "audio_take" && sh.Audio.TakeID != nil {
			spoken++
		}
	}
	if spoken == 0 {
		t.Error("no Shot names its locked audio Take")
	}
	// Measuring durations changes no Storyboard Version.
	if n := f.e.count(`SELECT count(*) FROM storyboard_versions`); n != versionsBefore {
		t.Errorf("%d Storyboard Versions, was %d", n, versionsBefore)
	}

	// FFprobe: 1080x1920, 30 fps constant, H.264 and AAC, embedded subtitles and the AI Disclosure marker.
	path := fmt.Sprintf("/api/v1/brands/%d/video-versions/%d", f.brandID, vv.ID)
	st, data := f.get(f.other, path+"/download")
	if st != http.StatusOK || !strings.HasPrefix(f.other.header.Get("Content-Disposition"), "attachment") || f.other.header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("download: status %d, %q", st, f.other.header)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != vv.Checksum || int64(len(data)) != vv.SizeBytes {
		t.Errorf("checksum or size of the download differs from the Video Version's")
	}
	info := probeFile(t, data)
	vc, w, h, _ := info.Stream("video")
	ac, _, _, hasAudio := info.Stream("audio")
	sc, _, _, hasSubs := info.Stream("subtitle")
	if vc != "h264" || w != 1080 || h != 1920 || !hasAudio || ac != "aac" || !hasSubs || sc != "mov_text" {
		t.Errorf("streams %+v", info.Streams)
	}
	for _, s := range info.Streams {
		if s.CodecType == "video" && (s.RFrameRate != "30/1" || s.AvgFrameRate != "30/1") {
			t.Errorf("frame rate %s (average %s), want constant 30/1", s.RFrameRate, s.AvgFrameRate)
		}
	}
	if !strings.Contains(info.Format.Tags["comment"], "AI Disclosure") {
		t.Errorf("tags %v: no AI Disclosure marker", info.Format.Tags)
	}
	if d := info.Seconds()*1000 - float64(vv.DurationMs); d > 500 || d < -500 {
		t.Errorf("file is %.0f ms, manifest says %d", info.Seconds()*1000, vv.DurationMs)
	}

	// The SOP export target: H.264 CRF 19 yuv420p, AAC 48 kHz stereo at 192 kbps. FFmpeg's AAC encoder takes the rate as an
	// average to aim at and spends less on silence, so the probed rate may only be lower.
	for _, s := range info.Streams {
		if s.CodecType == "video" && s.PixFmt != "yuv420p" {
			t.Errorf("pixel format %s, want yuv420p", s.PixFmt)
		}
		if br, _ := strconv.Atoi(s.BitRate); s.CodecType == "audio" && (s.SampleRate != "48000" || s.Channels != 2 || s.ChannelLayout != "stereo" || br <= 0 || br > 200_000) {
			t.Errorf("audio %s Hz, %d channels (%s), %s bit/s, want 48000 Hz stereo at no more than 192 kbps", s.SampleRate, s.Channels, s.ChannelLayout, s.BitRate)
		}
	}
	if !bytes.Contains(data, []byte("crf=19.0")) { // x264 writes its settings into the stream
		t.Error("the H.264 stream was not encoded at CRF 19")
	}
	// Loudness: an EBU R128 measure of the file is -16 LUFS integrated within 1 LU, its true peak at most -1 dBTP, and the
	// manifest records the target and the measured result.
	lufs, peak := ebur128(t, data)
	if math.Abs(lufs+16) > 1 || peak > -1 {
		t.Errorf("loudness %.1f LUFS, true peak %.1f dBTP, want -16 LUFS within 1 LU and at most -1 dBTP", lufs, peak)
	}
	if l := m.Loudness; l == nil || l.TargetLUFS != -16 || l.TargetTruePeakDBTP != -1 || l.MeasuredLUFS == nil || math.Abs(*l.MeasuredLUFS-lufs) > 0.5 ||
		l.MeasuredTruePeakDBTP == nil || *l.MeasuredTruePeakDBTP > -1 {
		t.Errorf("manifest loudness %+v, measured %.1f LUFS", l, lufs)
	}

	// The sidecar subtitles, WebVTT and SRT with the same cues, a ranged stream for the player, and the audit trail.
	st, vtt := f.get(f.other, path+"/subtitles")
	if st != http.StatusOK || !strings.HasPrefix(string(vtt), "WEBVTT") || !strings.HasPrefix(f.other.header.Get("Content-Type"), "text/vtt") {
		t.Errorf("subtitles: status %d, %q", st, vtt)
	}
	st, srt := f.get(f.other, path+"/subtitles.srt")
	if st != http.StatusOK || f.other.header.Get("Content-Type") != "application/x-subrip" || !strings.HasPrefix(f.other.header.Get("Content-Disposition"), "attachment") ||
		!strings.HasPrefix(string(srt), "1\n00:00:00,000 --> ") {
		t.Errorf("SRT: status %d, %q, %q", st, f.other.header, srt)
	}
	timings := func(b []byte) (out []string) {
		for line := range strings.SplitSeq(string(b), "\n") {
			if strings.Contains(line, " --> ") {
				out = append(out, strings.ReplaceAll(line, ".", ","))
			}
		}
		return out
	}
	if v, s := timings(vtt), timings(srt); len(s) != m.Subtitles.Cues || !slices.Equal(v, s) {
		t.Errorf("SRT cues %q, WebVTT cues %q, manifest %d", s, v, m.Subtitles.Cues)
	}
	// The API names the SRT only for a Video Version that has one, so a screen never offers a broken link.
	if got := f.video(f.other, f.vs[0].ID).Video.Versions[0].SRTURL; got != path+"/subtitles.srt" {
		t.Errorf("srtUrl %q", got)
	}
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE video_versions SET srt_uri = '' WHERE id = $1`, vv.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.video(f.other, f.vs[0].ID).Video.Versions[0].SRTURL; got != "" {
		t.Errorf("srtUrl of a video from before SRT: %q", got)
	}
	req := f.other.send("GET", path+"/stream", "", nil, map[string]string{"Range": "bytes=0-99"}, nil)
	if req != http.StatusPartialContent || len(f.other.body) != 100 {
		t.Errorf("range: status %d, %d bytes", req, len(f.other.body))
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'video_version.downloaded' AND actor_user_id = $1`, f.e.userID("editor@mitra.test")); n != 1 {
		t.Errorf("%d download audit events, want 1", n)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'video_version.assembled' AND actor_user_id IS NULL AND subject_id = $1 AND brand_id = $2`, vv.ID, f.brandID); n != 1 {
		t.Errorf("%d assembly audit events, want 1", n)
	}

	// The other Variant still misses its hook and CTA: no Video Version.
	if got := f.video(f.other, f.vs[1].ID); got.Video == nil || len(got.Video.Versions) != 0 {
		t.Errorf("Variant 2: %+v", got.Video)
	}
}

func TestChangingASelectedTakeMakesANewVideoVersionAndLeavesTheEarlierOneAsItWas(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	takes := f.takesOf(v)
	var spare int // a Shot with a second Take: a talking Shot queues two candidates
	for i, ids := range takes {
		for _, id := range ids {
			f.pass(id)
		}
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
		if len(ids) > 1 && spare == 0 {
			spare = i + 1
		}
	}
	if spare == 0 {
		t.Skip("no Shot has a second Take")
	}
	spare--
	first := f.waitForVideoVersions(v.ID, 1)[0]
	path := fmt.Sprintf("/api/v1/brands/%d/video-versions/", f.brandID)
	_, before := f.get(f.other, path+fmt.Sprint(first.ID)+"/stream")

	// Choosing the Selected Take again changes nothing; choosing another one makes version 2.
	f.other.selectTake(f.brandID, v.ID, v.Shots[spare].ID, takes[spare][0])
	if st := f.other.selectTake(f.brandID, v.ID, v.Shots[spare].ID, takes[spare][1]); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	got := f.waitForVideoVersions(v.ID, 2)
	if got[0].Version != 2 || got[1].Version != 1 || got[0].Manifest.Shots[spare].SelectedTakeID != takes[spare][1] || got[1].Manifest.Shots[spare].SelectedTakeID != takes[spare][0] {
		t.Fatalf("versions %+v", got)
	}
	// The earlier one is exactly what it was: same row, same bytes.
	if got[1].Checksum != first.Checksum || got[1].ID != first.ID {
		t.Errorf("version 1 changed: %+v", got[1])
	}
	if _, after := f.get(f.other, path+fmt.Sprint(first.ID)+"/stream"); string(after) != string(before) {
		t.Error("version 1's bytes changed")
	}
	time.Sleep(300 * time.Millisecond)
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE storyboard_version_id = $1`, v.ID); n != 2 {
		t.Errorf("%d Video Versions, want 2", n)
	}
}

// Variant 1's hook is used by Variant 1 only: choosing another Selected Take for it makes Variant 1 a new Video Version
// and leaves Variant 2 with the Selected Takes and the one Video Version it had.
func TestChangingTheSelectedTakeOfAShotOnlyOneVariantUsesLeavesTheOtherVariantAsItWas(t *testing.T) {
	f := newQCFixture(t)
	v1, v2 := f.vs[0], f.vs[1]
	hook := v1.Shots[0].ID
	f.selectEverywhere()
	hookTakes := f.takesOf(v1)[0]
	if len(hookTakes) < 2 {
		t.Fatalf("the talking hook has %d Takes, want two candidates", len(hookTakes))
	}
	before := f.waitForVideoVersions(v2.ID, 1)[0]
	selectedBefore := f.selected(v2)

	if st := f.other.selectTake(f.brandID, v1.ID, hook, hookTakes[1]); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	if got := f.waitForVideoVersions(v1.ID, 2); got[0].Manifest.Shots[0].SelectedTakeID != hookTakes[1] {
		t.Fatalf("Variant 1's new Video Version: %+v", got[0].Manifest.Shots[0])
	}
	time.Sleep(300 * time.Millisecond) // an assembly queued for Variant 2 would have started by now
	after := f.waitForVideoVersions(v2.ID, 1)[0]
	if after.ID != before.ID || after.Checksum != before.Checksum || after.Version != before.Version {
		t.Errorf("Variant 2's Video Version changed: %+v, was %+v", after, before)
	}
	if got := f.selected(v2); !slices.Equal(got, selectedBefore) {
		t.Errorf("Variant 2's Selected Takes %v, were %v", got, selectedBefore)
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE storyboard_version_id = $1`, v2.ID); n != 1 {
		t.Errorf("%d Video Versions of Variant 2, want 1", n)
	}
}

// selectEverywhere passes every video Take, selects each Shot's first Take in every Variant's version and waits for each
// Variant's first Video Version. It returns a Shot both Variants list.
func (f *qcFixture) selectEverywhere() (shared int64) {
	f.e.t.Helper()
	passed, listed := map[int64]bool{}, map[int64]int{}
	for _, v := range f.vs {
		for i, ids := range f.takesOf(v) {
			for _, id := range ids {
				if !passed[id] {
					passed[id] = true
					f.pass(id)
				}
			}
			if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
				f.e.t.Fatalf("select: status %d, %s", st, f.other.body)
			}
			if listed[v.Shots[i].ID]++; listed[v.Shots[i].ID] == 2 {
				shared = v.Shots[i].ID
			}
		}
	}
	for _, v := range f.vs {
		f.waitForVideoVersions(v.ID, 1)
	}
	return shared
}

// selected lists the Selected Takes a Variant's page shows, sorted.
func (f *qcFixture) selected(v versionJSON) []int64 {
	f.e.t.Helper()
	var out []int64
	for _, tk := range f.takes(f.other, v).Production.Takes {
		if tk.Selected {
			out = append(out, tk.ID)
		}
	}
	slices.Sort(out)
	return out
}

// newPassTake adds a licensed copy of the Shot's first video Take as a new Take, reviewed PASS: a second Take to choose.
func (f *qcFixture) newPassTake(shotID int64) int64 {
	f.e.t.Helper()
	var id int64
	if err := f.e.pool.QueryRow(f.e.t.Context(), `INSERT INTO takes (kind, uri, checksum, duration_ms, size_bytes, brand_id, shot_id, source, license_note, imported_by, poster_uri)
		SELECT kind, uri, checksum, duration_ms, size_bytes, brand_id, shot_id, 'imported', 'Lisensi stok', $2, poster_uri
		FROM takes WHERE shot_id = $1 AND kind = 'video' ORDER BY id LIMIT 1 RETURNING id`, shotID, f.e.userID("editor@mitra.test")).Scan(&id); err != nil {
		f.e.t.Fatal(err)
	}
	f.pass(id)
	return id
}

// ADR-0016: a new Selected Take for a Shot both Variants list, chosen in Variant 1's version, makes Variant 1 its next
// Video Version and leaves Variant 2's Selected Takes and Video Versions as they were.
func TestSelectingATakeForASharedShotInOneVariantReassemblesOnlyThatVariant(t *testing.T) {
	f := newQCFixture(t)
	v1, v2 := f.vs[0], f.vs[1]
	shared := f.selectEverywhere()
	before := f.waitForVideoVersions(v2.ID, 1)[0]
	selectedBefore := f.selected(v2)

	take := f.newPassTake(shared)
	if st := f.other.selectTake(f.brandID, v1.ID, shared, take); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	got := f.waitForVideoVersions(v1.ID, 2)
	if !slices.ContainsFunc(got[0].Manifest.Shots, func(s assembly.ManifestShot) bool { return s.ShotID == shared && s.SelectedTakeID == take }) {
		t.Fatalf("Variant 1's new Video Version: %+v", got[0].Manifest.Shots)
	}
	time.Sleep(300 * time.Millisecond) // an assembly queued for Variant 2 would have started by now
	after := f.waitForVideoVersions(v2.ID, 1)[0]
	if after.ID != before.ID || after.Checksum != before.Checksum || after.Version != before.Version {
		t.Errorf("Variant 2's Video Version changed: %+v, was %+v", after, before)
	}
	if got := f.selected(v2); !slices.Equal(got, selectedBefore) || slices.Contains(got, take) {
		t.Errorf("Variant 2's Selected Takes %v, were %v", got, selectedBefore)
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE storyboard_version_id = $1`, v2.ID); n != 1 {
		t.Errorf("%d Video Versions of Variant 2, want 1", n)
	}
}

// "Pakai juga di Variant lain": the Editor applies the Take chosen in Variant 1 to Variant 2's version too, and each of
// them assembles its next Video Version with it.
func TestUsingATakeInOtherVariantsSetsItThereAndAssemblesEachOfThem(t *testing.T) {
	f := newQCFixture(t)
	v1, v2 := f.vs[0], f.vs[1]
	shared := f.selectEverywhere()
	take := f.newPassTake(shared)

	if st := f.other.selectTake(f.brandID, v1.ID, shared, take, v2.ID); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	for _, v := range f.vs {
		got := f.waitForVideoVersions(v.ID, 2)
		if !slices.ContainsFunc(got[0].Manifest.Shots, func(s assembly.ManifestShot) bool { return s.ShotID == shared && s.SelectedTakeID == take }) {
			t.Errorf("version %d's new Video Version: %+v", v.ID, got[0].Manifest.Shots)
		}
		if !slices.Contains(f.selected(v), take) {
			t.Errorf("version %d does not show the Take as selected", v.ID)
		}
	}
	// Variant 1's page now shows Variant 2 using the Take.
	if got := f.takes(f.other, v1).Production.OtherVariants; !slices.Contains(got, otherVariantJSON{ShotID: shared, StoryboardVersionID: v2.ID, VariantPosition: 2, Version: 1, SelectedTakeID: take}) {
		t.Errorf("other Variants %+v", got)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'take.selected' AND subject_id = $1`, take); n != 2 {
		t.Errorf("%d selection events, want one per version", n)
	}
}

func TestOnlyAgencyStaffOfTheBrandSeeAndDownloadAVideoVersion(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	for i, ids := range f.takesOf(v) {
		f.pass(ids[0])
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
	vv := f.waitForVideoVersions(v.ID, 1)[0]
	path := fmt.Sprintf("/api/v1/brands/%d/video-versions/%d", f.brandID, vv.ID)
	for _, who := range []struct {
		name string
		b    *browser
		want int
	}{{"QC Reviewer", f.qc, http.StatusOK}, {"Account Manager", f.manager, http.StatusOK}, {"Client Viewer", f.viewer, http.StatusForbidden}} {
		for _, suffix := range []string{"/stream", "/download", "/subtitles"} {
			if st, _ := f.get(who.b, path+suffix); st != who.want {
				t.Errorf("%s %s: status %d, want %d", who.name, suffix, st, who.want)
			}
		}
	}
	if got := f.video(f.viewer, v.ID); got.Video != nil {
		t.Errorf("the Client Viewer's page carries video: %+v", got.Video)
	}
	// A person of another Brand, and an id nobody has, find nothing.
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "editor")
	for _, p := range []string{path, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d", other.ID, vv.ID), fmt.Sprintf("/api/v1/brands/%d/video-versions/999999", f.brandID)} {
		for _, suffix := range []string{"/stream", "/download"} {
			if st, _ := f.get(stranger, p+suffix); st != http.StatusNotFound {
				t.Errorf("stranger %s%s: status %d, want 404", p, suffix, st)
			}
		}
	}
	if st, _ := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/999999/stream", f.brandID)); st != http.StatusNotFound {
		t.Errorf("unknown id: status %d, want 404", st)
	}
}

func (f *qcFixture) retryAssembly(who *browser, versionID int64) int {
	f.e.t.Helper()
	return who.do("POST", fmt.Sprintf("/api/v1/brands/%d/storyboard-versions/%d/assembly-retries", f.brandID, versionID), nil, nil)
}

func TestAnAssemblyThatKeepsFailingIsShownWithItsReasonAndAnEditorCanReassemble(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	takes := f.takesOf(v)
	for _, ids := range takes {
		f.pass(ids[0])
	}
	// The first Shot's Selected Take is a file that is not media, so FFmpeg cannot assemble this Variant.
	var uri string
	if err := f.e.pool.QueryRow(context.Background(), `SELECT uri FROM takes WHERE id = $1`, takes[0][0]).Scan(&uri); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.e.files, filepath.FromSlash(uri))
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("not media"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, ids := range takes {
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}

	// After its last attempt the page says why, instead of assembling for ever.
	deadline := time.Now().Add(60 * time.Second)
	var got videoView
	for {
		if got = f.video(f.other, v.ID); got.Video != nil && got.Video.Failure != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no assembly failure in time: %s", f.other.body)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if fl := got.Video.Failure; fl.Code != "unreadable_take" || fl.TakeID != takes[0][0] || got.Video.Assembling || len(got.Video.Versions) != 0 || !got.Video.CanRetry {
		t.Errorf("failed assembly: %+v, assembling %v, %d versions, can retry %v", got.Video.Failure, got.Video.Assembling, len(got.Video.Versions), got.Video.CanRetry)
	}
	if strings.Contains(f.other.body, uri) || strings.Contains(f.other.body, f.e.files) {
		t.Error("the response names a file path")
	}
	if rv := f.video(f.qc, v.ID); rv.Video == nil || rv.Video.CanRetry {
		t.Errorf("a QC Reviewer may not retry: %+v", rv.Video)
	}

	// Only an Editor or Account Manager of the Brand retries, and only a failed assembly.
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "editor")
	for name, c := range map[string]struct {
		who  *browser
		id   int64
		want int
	}{"QC Reviewer": {f.qc, v.ID, http.StatusForbidden}, "Client Viewer": {f.viewer, v.ID, http.StatusForbidden}, "nothing failed": {f.other, f.vs[1].ID, http.StatusConflict}} {
		if st := f.retryAssembly(c.who, c.id); st != c.want {
			t.Errorf("%s: status %d, want %d", name, st, c.want)
		}
	}
	if st := stranger.do("POST", fmt.Sprintf("/api/v1/brands/%d/storyboard-versions/%d/assembly-retries", f.brandID, v.ID), nil, nil); st != http.StatusNotFound {
		t.Errorf("stranger: status %d, want 404", st)
	}

	// With the file good again, "Rakit ulang" assembles it, clears the failure and is audited.
	if err := os.WriteFile(file, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if st := f.retryAssembly(f.other, v.ID); st != http.StatusAccepted {
		t.Fatalf("retry: status %d, %s", st, f.other.body)
	}
	f.waitForVideoVersions(v.ID, 1)
	if got := f.video(f.other, v.ID); got.Video.Failure != nil {
		t.Errorf("failure after a good assembly: %+v", got.Video.Failure)
	}
	for _, action := range []string{"video_version.assembly_failed", "video_version.reassembly_requested"} {
		if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND brand_id = $2`, action, f.brandID); n != 1 {
			t.Errorf("%d %s audit events, want 1", n, action)
		}
	}
}

func TestAVideoVersionPosterIsServedUnderTheMediaPolicyAndAMissingOneIsAbsent(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	for i, ids := range f.takesOf(v) {
		f.pass(ids[0])
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
	vv := f.waitForVideoVersions(v.ID, 1)[0]
	path := fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/poster", f.brandID, vv.ID)
	if vv.PosterURL != path {
		t.Fatalf("poster URL %q, want %q", vv.PosterURL, path)
	}
	if st, img := f.get(f.other, path); st != http.StatusOK || !strings.HasPrefix(f.other.header.Get("Content-Type"), "image/jpeg") || !bytes.HasPrefix(img, []byte{0xff, 0xd8}) {
		t.Errorf("poster: status %d, type %q", st, f.other.header.Get("Content-Type"))
	}
	if st, _ := f.get(f.viewer, path); st != http.StatusForbidden {
		t.Errorf("Client Viewer: status %d, want 403", st)
	}
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "editor")
	for _, p := range []string{path, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/poster", other.ID, vv.ID), fmt.Sprintf("/api/v1/brands/%d/video-versions/999999/poster", f.brandID)} {
		if st, _ := f.get(stranger, p); st != http.StatusNotFound {
			t.Errorf("stranger %s: status %d, want 404", p, st)
		}
	}
	// An older Video Version, or one whose extraction failed, has no URL and nothing to fetch; its video still plays.
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE video_versions SET poster_uri = '' WHERE id = $1`, vv.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.video(f.other, v.ID); got.Video == nil || len(got.Video.Versions) != 1 || got.Video.Versions[0].PosterURL != "" {
		t.Errorf("a Video Version without a poster: %+v", got.Video)
	}
	if st, _ := f.get(f.other, path); st != http.StatusNotFound {
		t.Errorf("missing poster: status %d, want 404", st)
	}
	if st, _ := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/stream", f.brandID, vv.ID)); st != http.StatusOK {
		t.Errorf("the Video Version without a poster does not play: status %d", st)
	}
}

// A voice-over Shot gets its own speech when the version is locked, as a talking Shot does (SOP Step 10). Assembly lays
// that audio under the Selected Take and lets the Shot last as long as the speech, so it is never cut; a Shot without
// audio lasts its target duration.
func TestVoiceOverSpeechIsLaidUnderTheSelectedTakeAndTheShotLastsAsLongAsItsAudio(t *testing.T) {
	f := &qcFixture{productionFixture: newProductionFixture(t, nil), reviewer: "qc@mitra.test"}
	ad := f.ad(f.other, "Pesan", 1)
	v := f.versions(f.other, ad)[0]
	asset := v.Options.SKUs[0].Assets[0].ID
	voiceOver := v.Shots[1].ID
	for _, s := range v.Shots {
		body := shotBody(f.skuID, asset)
		body["durationSeconds"], body["action"], body["dialogue"], body["audioMode"] = 6, "Aksi "+s.Role, "", "silent"
		if s.ID == voiceOver { // the fake speaks 400 ms a word: 20 words last 8 s, past the 6 s target
			body["dialogue"], body["audioMode"] = strings.TrimSpace(strings.Repeat("kata ", 20)), "voice_over"
		}
		if _, st := f.other.editShot(f.brandID, v.ID, s.ID, body); st != http.StatusOK {
			t.Fatalf("edit %s: status %d, %s", s.Role, st, f.other.body)
		}
	}
	v = f.versions(f.other, ad)[0]
	locked, st := f.other.lockStoryboard(f.brandID, v.ID)
	if st != http.StatusOK || locked.Plan.RenderJobs != 16 { // 5 Shots of 2 stills and an action video, and 1 voice
		t.Fatalf("lock: status %d, plan %+v", st, locked.Plan)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs j JOIN cost_entries c ON c.render_job_id = j.id WHERE j.shot_id = $1 AND j.step = 'voice'`, voiceOver); n != 1 {
		t.Fatalf("the voice-over Shot has %d voice Render Jobs with a Cost Entry, want 1", n)
	}
	f.settled(v.ID)
	var audioTake int64
	for _, tk := range f.takes(f.other, v).Production.Takes {
		if tk.ShotID == voiceOver && tk.Kind == "audio" {
			audioTake = tk.ID
		}
	}
	if audioTake == 0 || f.e.count(`SELECT duration_ms FROM takes WHERE id = $1`, audioTake) != 8000 {
		t.Fatalf("the voice-over Shot has no 8 s audio Take: %d", audioTake)
	}

	f.qc = f.e.joined(f.admin, f.brandID, f.reviewer, "qc_reviewer")
	for i, ids := range f.takesOf(v) {
		f.pass(ids[0])
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
	vv := f.waitForVideoVersions(v.ID, 1)[0]
	for i, sh := range vv.Manifest.Shots {
		want := int64(6000)
		if sh.ShotID == voiceOver {
			want = 8000
			if sh.Audio.Source != "audio_take" || sh.Audio.TakeID == nil || *sh.Audio.TakeID != audioTake {
				t.Errorf("the voice-over Shot's audio is %+v, want audio Take %d", sh.Audio, audioTake)
			}
		}
		if sh.TargetDurationMs != 6000 || sh.ActualDurationMs != want {
			t.Errorf("manifest Shot %d lasts %d ms (target %d), want %d", i, sh.ActualDurationMs, sh.TargetDurationMs, want)
		}
	}
	if vv.DurationMs != 32_000 || vv.Manifest.DurationMs != 32_000 {
		t.Errorf("the video lasts %d ms (manifest %d), want 8 s + 4 x 6 s", vv.DurationMs, vv.Manifest.DurationMs)
	}

	// FFprobe: the file holds the whole speech, with sound.
	st, data := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/download", f.brandID, vv.ID))
	if st != http.StatusOK {
		t.Fatalf("download: status %d", st)
	}
	info := probeFile(t, data)
	if _, _, _, ok := info.Stream("audio"); !ok {
		t.Errorf("no audio stream: %+v", info.Streams)
	}
	if d := info.Seconds()*1000 - 32_000; d > 500 || d < -500 {
		t.Errorf("the file lasts %.0f ms, want 32000", info.Seconds()*1000)
	}
}
