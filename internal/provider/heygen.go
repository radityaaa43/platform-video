package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/radityaaa43/platform-video/internal/storage"
)

// HeyGen is the Talking Video adapter: image + locked external audio through
// POST /v3/videos with the Avatar IV engine pinned (the default engine changes
// to Avatar 6 on 2027-01-01). The HeyGen voice is never used.
type HeyGen struct {
	APIKey          string
	BaseURL         string // default https://api.heygen.com
	HTTP            *http.Client
	MicrosPerSecond int64 // price assumption; the API reports no cost
	// Storage, when set, holds the still and the audio under the keys Submit is given (the worker's Takes); without it
	// they are file paths (provider-check).
	Storage storage.Storage
}

// HeyGenEngine is the pinned talking video engine.
const HeyGenEngine = "avatar_iv"

func (h *HeyGen) Name() string { return "heygen" }

func (h *HeyGen) base() string {
	if h.BaseURL == "" {
		return "https://api.heygen.com"
	}
	return h.BaseURL
}

func (h *HeyGen) EstimateVideoMicros(v TalkingVideo) int64 {
	return microsFor(v.AudioDurationMs, h.MicrosPerSecond, 1000)
}

// Submit uploads both assets (free, safe to repeat) and then creates the video.
func (h *HeyGen) Submit(ctx context.Context, v TalkingVideo) (string, error) {
	image, err := h.upload(ctx, v.ImagePath)
	if err != nil {
		return "", err
	}
	audio, err := h.upload(ctx, v.AudioPath)
	if err != nil {
		return "", err
	}
	body := map[string]any{
		"type":           "image",
		"image":          map[string]string{"type": "asset_id", "asset_id": image},
		"audio_asset_id": audio,
		"engine":         map[string]string{"type": HeyGenEngine},
		"resolution":     "1080p",
		"aspect_ratio":   "9:16",
		"title":          v.IdempotencyKey,
	}
	if v.Expressiveness != "" {
		body["expressiveness"] = v.Expressiveness
	}
	if v.MotionPrompt != "" {
		body["motion_prompt"] = v.MotionPrompt
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base()+"/v3/videos", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", v.IdempotencyKey)
	var out struct {
		Data struct {
			VideoID string `json:"video_id"`
		} `json:"data"`
	}
	if err := h.do(req, &out, true); err != nil {
		return "", err
	}
	if out.Data.VideoID == "" {
		return "", fmt.Errorf("%w: response without video_id", ErrAmbiguous)
	}
	return out.Data.VideoID, nil
}

// Find reconciles an uncertain submit: HeyGen has no lookup by idempotency key, so it lists the videos titled with the
// key (Submit sets the title) and only an exact title counts, because the filter matches substrings.
func (h *HeyGen) Find(ctx context.Context, key string) (string, bool, error) {
	q := url.Values{"title": {key}, "limit": {"100"}}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.base()+"/v3/videos?"+q.Encode(), nil)
		if err != nil {
			return "", false, err
		}
		var out struct {
			Data []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"data"`
			HasMore   bool   `json:"has_more"`
			NextToken string `json:"next_token"`
		}
		if err := h.do(req, &out, false); err != nil {
			return "", false, err
		}
		for _, v := range out.Data {
			if v.Title == key {
				return v.ID, true, nil
			}
		}
		if !out.HasMore || out.NextToken == "" {
			return "", false, nil
		}
		q.Set("token", out.NextToken)
	}
}

func (h *HeyGen) Status(ctx context.Context, id string) (VideoStatus, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.base()+"/v3/videos/"+url.PathEscape(id), nil)
	if err != nil {
		return VideoStatus{}, err
	}
	var out struct {
		Data struct {
			Status         string  `json:"status"`
			VideoURL       string  `json:"video_url"`
			Duration       float64 `json:"duration"`
			FailureCode    string  `json:"failure_code"`
			FailureMessage string  `json:"failure_message"`
		} `json:"data"`
	}
	if err := h.do(req, &out, false); err != nil {
		return VideoStatus{}, err
	}
	d := out.Data
	st := VideoStatus{VideoURL: d.VideoURL, DurationMs: int64(math.Round(d.Duration * 1000)),
		FailureCode: d.FailureCode, FailureMessage: d.FailureMessage, CostSource: "estimate"}
	st.CostMicros = microsFor(st.DurationMs, h.MicrosPerSecond, 1000)
	switch d.Status {
	case "completed":
		st.State = VideoCompleted
	case "failed":
		st.State = VideoFailed
	case "processing":
		st.State = VideoProcessing
	default: // pending, waiting and anything undocumented
		st.State = VideoPending
	}
	return st, nil
}

// Download fetches the signed, expiring video_url; poll again for a fresh link if it fails.
func (h *HeyGen) Download(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("download video: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (h *HeyGen) upload(ctx context.Context, path string) (string, error) {
	f, err := h.read(ctx, path)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return "", err
	}
	part.Write(f)
	w.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base()+"/v3/assets", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	var out struct {
		Data struct {
			AssetID string `json:"asset_id"`
		} `json:"data"`
	}
	if err := h.do(req, &out, false); err != nil {
		return "", fmt.Errorf("upload %s: %w", filepath.Base(path), err)
	}
	return out.Data.AssetID, nil
}

func (h *HeyGen) read(ctx context.Context, path string) ([]byte, error) {
	if h.Storage == nil {
		return os.ReadFile(path)
	}
	r, err := h.Storage.Open(ctx, path, 0, -1)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// do sends req and decodes data. Only paid calls (paid=true) turn transport
// failures into ErrAmbiguous; uploads and reads are free and simply fail.
func (h *HeyGen) do(req *http.Request, out any, paid bool) error {
	req.Header.Set("x-api-key", h.APIKey)
	resp, err := h.HTTP.Do(req)
	if err != nil {
		if paid {
			return fmt.Errorf("%w: %v", ErrAmbiguous, err)
		}
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		if paid {
			return fmt.Errorf("%w: %v", ErrAmbiguous, err)
		}
		return err
	}
	if resp.StatusCode/100 != 2 {
		if !paid {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, body)
		}
		return classify(resp, body)
	}
	if err := json.Unmarshal(body, out); err != nil && paid {
		return fmt.Errorf("%w: decoding response: %v", ErrAmbiguous, err)
	} else if err != nil {
		return err
	}
	return nil
}
