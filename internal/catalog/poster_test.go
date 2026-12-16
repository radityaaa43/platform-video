package catalog_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/storage"
)

func TestStorePosterKeepsAFrameAndNeverFailsOnAFileItCannotRead(t *testing.T) {
	st, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	clip := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=90x160:rate=30:duration=1", "-pix_fmt", "yuv420p", clip).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
	f, err := os.Open(clip)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	key := catalog.StorePoster(t.Context(), st, 7, "abc", f)
	if key != "brands/7/posters/abc.jpg" {
		t.Fatalf("key %q", key)
	}
	r, err := catalog.OpenPoster(t.Context(), st, key)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if head, _ := io.ReadAll(io.LimitReader(r, 2)); !bytes.Equal(head, []byte{0xff, 0xd8}) {
		t.Errorf("the poster is not a JPEG: % x", head)
	}

	if key := catalog.StorePoster(t.Context(), st, 7, "bad", strings.NewReader("not a video")); key != "" {
		t.Errorf("a file FFmpeg cannot read got the poster %q, want none", key)
	}
	if _, err := st.Open(t.Context(), "brands/7/posters/bad.jpg", 0, -1); err == nil {
		t.Error("a failed extraction left an object behind")
	}
}
