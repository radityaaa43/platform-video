package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// maxPoster bounds what OpenPoster reads: a 360 px JPEG is a few tens of kilobytes.
const maxPoster = 1 << 20

const posterTimeout = 30 * time.Second

// StorePoster extracts one frame of the MP4 as a small JPEG and stores it in the Brand's storage, named by the video's
// checksum so the same video shares one poster. It returns the object key, or "" when no poster could be made: a poster
// only decorates a Take or Video Version, so a failure is logged and never stops its creation.
func StorePoster(ctx context.Context, st storage.Storage, brandID int64, sum string, video io.Reader) string {
	key, err := storePoster(ctx, st, brandID, sum, video)
	if err != nil {
		slog.WarnContext(ctx, "extracting a poster failed; the video has none", "brand_id", brandID, "checksum", sum, "error", err)
		return ""
	}
	return key
}

func storePoster(ctx context.Context, st storage.Storage, brandID int64, sum string, video io.Reader) (string, error) {
	dir, err := os.MkdirTemp("", "poster-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in.mp4"), filepath.Join(dir, "poster.jpg")
	// FFmpeg needs a seekable file: an MP4's index may sit at the end.
	// shortcut: the whole video is spooled to a temp file with no size cap of its own (uploads are capped at MaxFileSize, assembled output is bounded by its Shots); cap it if a larger source ever reaches here.
	f, err := os.Create(in)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, video)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, posterTimeout)
	defer cancel()
	// thumbnail picks the most representative of the first 30 frames, so a fade-in does not make the poster black.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-protocol_whitelist", "file", "-i", in,
		"-vf", "thumbnail=30,scale=360:-2", "-frames:v", "1", "-q:v", "5", out)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	jpg, err := os.Open(out)
	if err != nil {
		return "", err
	}
	defer jpg.Close()
	key := fmt.Sprintf("brands/%d/posters/%s.jpg", brandID, sum)
	if _, err := st.Put(ctx, key, jpg); err != nil {
		return "", err
	}
	return key, nil
}

// OpenPoster opens a stored poster for http.ServeContent. The caller has run the policy; a poster that is gone from
// storage is access.ErrNotVisible, like one that was never made.
func OpenPoster(ctx context.Context, st storage.Storage, key string) (io.ReadSeekCloser, error) {
	r, err := st.Open(ctx, key, 0, -1)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, access.ErrNotVisible
	} else if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxPoster))
	if err != nil {
		return nil, err
	}
	return posterReader{bytes.NewReader(b)}, nil
}

type posterReader struct{ *bytes.Reader }

func (posterReader) Close() error { return nil }
