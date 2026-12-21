package api_test

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Frames are compared in 8-bit gray at a quarter of 1080x1920.
const frameW, frameH = 270, 480

// grayFrames runs FFmpeg with args and reads the frames it writes.
func grayFrames(t *testing.T, args ...string) [][]byte {
	t.Helper()
	args = append(append([]string{"-nostdin", "-v", "error"}, args...), "-f", "rawvideo", "-pix_fmt", "gray", "-")
	out, err := exec.Command("ffmpeg", args...).Output()
	if err != nil || len(out) == 0 || len(out)%(frameW*frameH) != 0 {
		t.Fatalf("ffmpeg %v: %v, %d bytes", args, err, len(out))
	}
	var frames [][]byte
	for i := 0; i < len(out); i += frameW * frameH {
		frames = append(frames, out[i:i+frameW*frameH])
	}
	return frames
}

// overlaidShare is the share of pixels between rows y0 and y1 (of 1920) that differ clearly from the closest reference frame.
func overlaidShare(frame []byte, refs [][]byte, y0, y1 int) float64 {
	best := 1.0
	for _, ref := range refs {
		var n int
		for i := y0 / 4 * frameW; i < y1/4*frameW; i++ {
			if d := int(frame[i]) - int(ref[i]); d > 48 || d < -48 {
				n++
			}
		}
		best = min(best, float64(n)/float64((y1-y0)/4*frameW))
	}
	return best
}

func tempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAssemblyBurnsTheBriefsCTAOntoTheCTAShotAndAVisibleAIDisclosureThroughout(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	for i, ids := range f.takesOf(v) {
		f.pass(ids[0])
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
	vv := f.waitForVideoVersions(v.ID, 1)[0]
	var cta string
	if err := f.e.pool.QueryRow(t.Context(), `SELECT cta FROM campaigns WHERE brand_id = $1`, f.brandID).Scan(&cta); err != nil {
		t.Fatal(err)
	}

	// The manifest records the CTA burned onto the CTA Shot, at that Shot's time, and the visible disclosure label.
	m := vv.Manifest
	var ctaShots int
	for _, sh := range m.Shots {
		if sh.Role != "cta" {
			continue
		}
		ctaShots++
		if m.CTA == nil || m.CTA.Text != cta || m.CTA.ShotID != sh.ShotID || m.CTA.StartMs != sh.StartMs || m.CTA.EndMs != sh.StartMs+sh.ActualDurationMs {
			t.Errorf("manifest CTA %+v, want %q on Shot %+v", m.CTA, cta, sh)
		}
	}
	if ctaShots != 1 {
		t.Fatalf("%d CTA Shots in %+v, want 1", ctaShots, m.Shots)
	}
	if m.AIDisclosure.Label != "Konten buatan AI" || m.AIDisclosure.Marker != "metadata" {
		t.Errorf("manifest AI Disclosure %+v", m.AIDisclosure)
	}

	// Frames in the middle of each Shot, against the Shot's Selected Take cut and scaled the same way: the disclosure
	// sits in the top safe area of every Shot, the CTA in the bottom safe area of the CTA Shot only, and the middle of
	// the frame (faces, hands, product) is left as it was.
	_, data := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/download", f.brandID, vv.ID))
	video := tempFile(t, "video.mp4", data)
	for _, sh := range m.Shots {
		st, take := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/takes/%d/stream", f.brandID, sh.SelectedTakeID))
		if st != http.StatusOK {
			t.Fatalf("Take %d: status %d", sh.SelectedTakeID, st)
		}
		offset := sh.ActualDurationMs / 2
		frame := grayFrames(t, "-ss", fmt.Sprintf("%.3f", float64(sh.StartMs+offset)/1000), "-i", video, "-frames:v", "1", "-vf", "scale=270:480")[0]
		first := max(offset*30/1000-3, 0) // a window of frames around the same moment of the Take
		refs := grayFrames(t, "-i", tempFile(t, "take.mp4", take), "-vf",
			fmt.Sprintf("fps=30,scale=1080:1920,setsar=1,tpad=stop_mode=clone:stop_duration=60,trim=start_frame=%d:end_frame=%d,scale=270:480", first, first+7))
		top, middle, bottom := overlaidShare(frame, refs, 0, 384), overlaidShare(frame, refs, 480, 960), overlaidShare(frame, refs, 960, 1536)
		if top < 0.01 {
			t.Errorf("Shot %d (%s): no disclosure label in the top safe area (%.4f changed)", sh.ShotID, sh.Role, top)
		}
		if middle > 0.002 {
			t.Errorf("Shot %d (%s): the middle of the frame changed (%.4f)", sh.ShotID, sh.Role, middle)
		}
		if sh.Role == "cta" && bottom < 0.01 {
			t.Errorf("CTA Shot %d: no CTA in the bottom safe area (%.4f changed)", sh.ShotID, bottom)
		}
		if sh.Role != "cta" && bottom > 0.002 {
			t.Errorf("Shot %d (%s): an overlay in the bottom safe area outside the CTA Shot (%.4f changed)", sh.ShotID, sh.Role, bottom)
		}
	}
}
