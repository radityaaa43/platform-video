package production

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// qcFrames is how many frames a vision QC Provider gets from a Take or Video Version, spread over its length.
const qcFrames = 12

// takeMedia samples a Take for a vision QC Provider: its frames, the master portrait and SKU reference it must match, and
// its Shot's spoken line when lip-sync is judged.
func (r *Runner) takeMedia(brandID, takeID int64, aspects []string) func(context.Context) (provider.QCMedia, error) {
	return func(ctx context.Context) (provider.QCMedia, error) {
		t, err := db.New(r.Pool).GetTakeQCMedia(ctx, db.GetTakeQCMediaParams{ID: takeID, BrandID: pgInt(brandID)})
		if err != nil {
			return provider.QCMedia{}, err
		}
		m := provider.QCMedia{}
		if slices.Contains(aspects, "lip_sync") {
			m.Transcript = t.Dialogue
		}
		m.Footage = t.Footage
		for _, ref := range []struct {
			key string
			dst *[]byte
		}{{t.PortraitKey, &m.Portrait}, {t.ProductKey, &m.Product}} {
			if ref.key == "" {
				continue
			}
			f, err := r.sampleFrames(ctx, ref.key, 0)
			if err != nil {
				return m, fmt.Errorf("reference: %w", err)
			}
			if len(f) > 0 {
				*ref.dst = f[0] // a SKU reference may be a video: its first frame shows the product
			}
		}
		m.Frames, err = r.sampleFrames(ctx, t.Uri, t.DurationMs)
		return m, err
	}
}

// videoMedia samples a Video Version for a vision QC Provider.
func (r *Runner) videoMedia(brandID, videoVersionID int64) func(context.Context) (provider.QCMedia, error) {
	return func(ctx context.Context) (provider.QCMedia, error) {
		v, err := db.New(r.Pool).GetVideoVersion(ctx, db.GetVideoVersionParams{ID: videoVersionID, BrandID: brandID})
		if err != nil {
			return provider.QCMedia{}, err
		}
		frames, err := r.sampleFrames(ctx, v.Uri, v.DurationMs)
		return provider.QCMedia{Frames: frames}, err
	}
}

// sampleFrames has FFmpeg take up to qcFrames frames spread evenly over a stored video, or the one frame of a keyframe
// still (no duration), as JPEGs 1024 px high, in order.
func (r *Runner) sampleFrames(ctx context.Context, key string, durationMs int64) ([][]byte, error) {
	src, err := r.Storage.Open(ctx, key, 0, -1)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	dir, err := os.MkdirTemp("", "qc-frames-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	// FFmpeg needs a seekable file: an MP4's index may sit at the end. A Take or Video Version is bounded by its Shots.
	in := filepath.Join(dir, "in")
	f, err := os.Create(in)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(f, src)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	vf := "scale=-2:1024"
	if durationMs > 0 {
		vf = fmt.Sprintf("fps=%.4f,%s", qcFrames*1000/float64(durationMs), vf)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-protocol_whitelist", "file", "-i", in,
		"-vf", vf, "-frames:v", strconv.Itoa(qcFrames), "-q:v", "4", filepath.Join(dir, "f%02d.jpg"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("sampling frames: ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	names, err := filepath.Glob(filepath.Join(dir, "f*.jpg"))
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	frames := make([][]byte, 0, len(names))
	for _, n := range names {
		b, err := os.ReadFile(n)
		if err != nil {
			return nil, err
		}
		frames = append(frames, b)
	}
	return frames, nil
}
