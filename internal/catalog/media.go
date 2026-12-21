package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // registers the JPEG decoder for image.DecodeConfig
	_ "image/png"  // registers the PNG decoder for image.DecodeConfig
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Limits of a Product Reference Pack import.
const (
	MaxFileSize      = 50 << 20  // bytes
	minSide, maxSide = 256, 8192 // pixels, per side
	maxVideoDuration = 60 * time.Second
	probeTimeout     = 30 * time.Second
)

// Rejection is the reason an upload was refused. Its text is the API error code, which the web app turns into
// an Indonesian message.
type Rejection string

const (
	FileTooLarge    Rejection = "file_too_large"
	UnsupportedType Rejection = "unsupported_type"
	InvalidImage    Rejection = "invalid_image"
	InvalidVideo    Rejection = "invalid_video"
	InvalidAudio    Rejection = "invalid_audio"
)

func (r Rejection) Error() string { return "upload rejected: " + string(r) }

// media is what inspecting an upload found out.
type media struct {
	kind, contentType string
	width, height     int32
	durationMs        pgtype.Int4
}

// inspect judges the quarantined object by its content, never its name: sniffed type, image dimensions, and
// for video and audio the streams and duration from FFprobe. It returns a Rejection for a file that fails.
func (s *Service) inspect(ctx context.Context, key string) (media, error) {
	head, err := s.Storage.Open(ctx, key, 0, 512)
	if err != nil {
		return media{}, err
	}
	sniff := make([]byte, 512)
	n, err := io.ReadFull(head, sniff)
	head.Close()
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return media{}, err
	}
	contentType := http.DetectContentType(sniff[:n])
	switch contentType {
	case "image/png", "image/jpeg":
		return s.inspectImage(ctx, key, contentType)
	case "video/mp4":
		return s.inspectVideo(ctx, key)
	case "audio/wave", "audio/mpeg":
		return s.inspectAudio(ctx, key, contentType)
	}
	return media{}, UnsupportedType
}

func (s *Service) inspectImage(ctx context.Context, key, contentType string) (media, error) {
	r, err := s.Storage.Open(ctx, key, 0, -1)
	if err != nil {
		return media{}, err
	}
	defer r.Close()
	cfg, format, err := image.DecodeConfig(r) // reads the header only: a huge canvas costs no memory
	if err != nil || "image/"+format != contentType || !sideOK(cfg.Width) || !sideOK(cfg.Height) {
		return media{}, InvalidImage
	}
	return media{kind: "image", contentType: contentType, width: int32(cfg.Width), height: int32(cfg.Height)}, nil
}

func sideOK(px int) bool { return px >= minSide && px <= maxSide }

type probeResult struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
	} `json:"format"`
}

// probeObject runs FFprobe on the object; bad is the Rejection for a file FFprobe cannot read.
func (s *Service) probeObject(ctx context.Context, key string, bad Rejection) (probeResult, error) {
	// FFprobe needs a seekable file (an MP4's index may sit at the end), so spool the object to a temporary one.
	tmp, err := os.CreateTemp("", "probe-*")
	if err != nil {
		return probeResult{}, err
	}
	defer os.Remove(tmp.Name())
	r, err := s.Storage.Open(ctx, key, 0, -1)
	if err != nil {
		tmp.Close()
		return probeResult{}, err
	}
	_, err = io.Copy(tmp, r)
	r.Close()
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return probeResult{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	// Arguments are separate, never a shell string; protocol_whitelist keeps a crafted file from reaching the network.
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-print_format", "json", "-show_format", "-show_streams", "-i", tmp.Name())
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return probeResult{}, bad // FFprobe could not read it, or took too long to try
		}
		return probeResult{}, fmt.Errorf("ffprobe: %w", err) // not installed, or not runnable: our fault, not the file's
	}
	var p probeResult
	if err := json.Unmarshal(stdout.Bytes(), &p); err != nil {
		return probeResult{}, bad
	}
	return p, nil
}

func (s *Service) inspectVideo(ctx context.Context, key string) (media, error) {
	p, err := s.probeObject(ctx, key, InvalidVideo)
	if err != nil {
		return media{}, err
	}
	seconds, err := strconv.ParseFloat(p.Format.Duration, 64)
	if err != nil || seconds <= 0 || seconds > maxVideoDuration.Seconds() || !strings.Contains(p.Format.FormatName, "mp4") {
		return media{}, InvalidVideo
	}
	for _, st := range p.Streams {
		if st.CodecType == "video" {
			if st.CodecName != "h264" || !sideOK(st.Width) || !sideOK(st.Height) {
				return media{}, InvalidVideo
			}
			ms := int32(math.Round(seconds * 1000))
			return media{kind: "video", contentType: "video/mp4", width: int32(st.Width), height: int32(st.Height), durationMs: pgtype.Int4{Int32: ms, Valid: true}}, nil
		}
	}
	return media{}, InvalidVideo
}

// inspectAudio decodes the header of a sniffed WAV or MP3 with FFprobe: it must hold an audio stream that lasts.
func (s *Service) inspectAudio(ctx context.Context, key, contentType string) (media, error) {
	p, err := s.probeObject(ctx, key, InvalidAudio)
	if err != nil {
		return media{}, err
	}
	seconds, err := strconv.ParseFloat(p.Format.Duration, 64)
	if err != nil || seconds <= 0 {
		return media{}, InvalidAudio
	}
	for _, st := range p.Streams {
		if st.CodecType == "audio" {
			return media{kind: "audio", contentType: contentType, durationMs: pgtype.Int4{Int32: int32(math.Round(seconds * 1000)), Valid: true}}, nil
		}
	}
	return media{}, InvalidAudio
}
