package assembly

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
)

// Info is what FFprobe reports of a file, in the fields assembly and its tests check.
type Info struct {
	Streams []struct {
		CodecType     string `json:"codec_type"`
		CodecName     string `json:"codec_name"`
		Width         int    `json:"width"`
		Height        int    `json:"height"`
		RFrameRate    string `json:"r_frame_rate"`
		AvgFrameRate  string `json:"avg_frame_rate"`
		PixFmt        string `json:"pix_fmt"`
		SampleRate    string `json:"sample_rate"`
		Channels      int    `json:"channels"`
		ChannelLayout string `json:"channel_layout"`
		BitRate       string `json:"bit_rate"`
	} `json:"streams"`
	Format struct {
		FormatName string            `json:"format_name"`
		Duration   string            `json:"duration"`
		Tags       map[string]string `json:"tags"`
	} `json:"format"`
}

// Seconds is the container duration.
func (i Info) Seconds() float64 {
	s, _ := strconv.ParseFloat(i.Format.Duration, 64)
	return s
}

// Stream returns the first stream of a codec type ("video", "audio", "subtitle").
func (i Info) Stream(codecType string) (codec string, width, height int, ok bool) {
	for _, s := range i.Streams {
		if s.CodecType == codecType {
			return s.CodecName, s.Width, s.Height, true
		}
	}
	return "", 0, 0, false
}

// Probe runs FFprobe on a local file. Arguments are separate, never a shell string, and only the file protocol is allowed.
func Probe(ctx context.Context, path string) (Info, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-print_format", "json", "-show_format", "-show_streams", "-i", path)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return Info{}, fmt.Errorf("ffprobe: %w: %s", err, stderr.String())
	}
	var info Info
	if err := json.Unmarshal(out.Bytes(), &info); err != nil {
		return Info{}, fmt.Errorf("ffprobe output: %w", err)
	}
	return info, nil
}
