package provider

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Fal is the image-to-video and Motion Transfer adapter: Wan 2.2 through the fal.ai queue API (Workflow V2 Step 09). Output
// is at most 720p; assembly scales it to 1080x1920. Every request opts out of fal's input and output storage, and inputs go
// as presigned URLs that expire within 15 minutes and are never logged or stored. fal has no idempotency key and no lookup
// by one, so an uncertain submit waits for an operator (Find), never a second paid submit.
type Fal struct {
	APIKey          string
	BaseURL         string // default https://queue.fal.run
	HTTP            *http.Client
	MicrosPerSecond int64 // FAL_USD_PER_SECOND: price per billed video second at 720p; fal reports no cost
	// Presign turns a Storage key (the keyframe Take, the motion clip) into a URL fal can fetch until ttl passes. Without
	// it nothing is sent.
	Presign func(ctx context.Context, key string, ttl time.Duration) (string, error)
	// Replace makes Motion Transfer put the keyframe's person into the motion clip (animate/replace) instead of moving the
	// keyframe with the clip's motion (animate/move, the default).
	Replace bool
}

const (
	falImageToVideo   = "fal-ai/wan/v2.2-a14b/image-to-video"
	falAnimateMove    = "fal-ai/wan/v2.2-14b/animate/move"
	falAnimateReplace = "fal-ai/wan/v2.2-14b/animate/replace"
	falApp            = "fal-ai/wan" // status and result URLs name only the owner and app
	falURLTTL         = 15 * time.Minute
	falFPS            = 16 // Wan 2.2's frame rate, and the rate fal counts billed video seconds at
	// shortcut: a motion clip is assumed to run at 30 fps, since its frames are what fal bills; read the reference's frame
	// rate when one is recorded at import.
	falMotionFPS = 30
)

func (f *Fal) Name() string { return "fal" }

// Model is the endpoint a route is sent to.
func (f *Fal) Model(route string) string {
	switch {
	case route != "motion_transfer":
		return falImageToVideo
	case f.Replace:
		return falAnimateReplace
	}
	return falAnimateMove
}

func (f *Fal) base() string {
	if f.BaseURL == "" {
		return "https://queue.fal.run"
	}
	return f.BaseURL
}

// frames is what one image-to-video asks for: the Shot's length at 16 fps plus the first frame, within Wan's 17 to 161.
func frames(seconds int) int { return min(max(seconds*falFPS+1, 17), 161) }

// EstimateActionMicros prices the frames fal bills, at 16 per billed second. Motion Transfer follows its clip: its length
// once known (at submit, so the ceiling holds against a long clip), else the Shot's.
func (f *Fal) EstimateActionMicros(a ActionVideo) int64 {
	n := int64(frames(a.DurationSeconds))
	if a.Route == "motion_transfer" {
		n = (max(int64(a.DurationSeconds)*1000, a.MotionDurationMs)*falMotionFPS + 999) / 1000
	}
	return microsFor(n, f.MicrosPerSecond, falFPS)
}

func (f *Fal) SubmitAction(ctx context.Context, a ActionVideo) (string, error) {
	if f.Presign == nil {
		return "", fmt.Errorf("%w: no Storage presigns URLs, which fal.ai needs to read the keyframe: nothing was sent", ErrRejected)
	}
	if a.Route == "motion_transfer" && a.MotionURI == "" {
		return "", fmt.Errorf("%w: a Motion Transfer needs a motion reference video among the Shot's source assets: nothing was sent", ErrRejected)
	}
	keys := []string{a.KeyframeURI}
	if a.Route == "motion_transfer" {
		keys = append(keys, a.MotionURI)
	}
	urls := make([]string, len(keys))
	for i, k := range keys {
		u, err := f.Presign(ctx, k, falURLTTL)
		if err != nil {
			return "", fmt.Errorf("%w: presigning an input: %v: nothing was sent", ErrRejected, err)
		}
		urls[i] = u
	}
	endpoint, body := f.Model(a.Route), map[string]any{"prompt": a.Prompt, "image_url": urls[0], "resolution": "720p",
		"aspect_ratio": "9:16", "num_frames": frames(a.DurationSeconds)}
	if a.Route == "motion_transfer" {
		// Animate takes no prompt and no length: the motion and its frames come from the clip.
		body = map[string]any{"image_url": urls[0], "video_url": urls[1], "resolution": "720p"}
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.base()+"/"+endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		RequestID string `json:"request_id"`
	}
	if err := f.do(req, &out, true, urls); err != nil {
		return "", err
	}
	if out.RequestID == "" {
		return "", fmt.Errorf("%w: response without request_id", ErrAmbiguous)
	}
	return out.RequestID, nil
}

// Find cannot reconcile: fal has no lookup by idempotency key, and inputs are not stored to match against. An operator
// finds the request in the fal dashboard and resolves the job (provider-check resolve); it is never submitted again.
func (f *Fal) Find(context.Context, string) (string, bool, error) {
	return "", false, ErrNoLookup
}

// Status reads the queue status and, once completed, the result's video URL. A failed request is also COMPLETED, with an
// error. The cost is left empty: only the job's estimate knows the frames fal bills.
func (f *Fal) Status(ctx context.Context, id string) (VideoStatus, error) {
	var st struct {
		Status    string `json:"status"`
		Error     string `json:"error"`
		ErrorType string `json:"error_type"`
	}
	if err := f.get(ctx, "/requests/"+url.PathEscape(id)+"/status", &st); err != nil {
		return VideoStatus{}, err
	}
	switch {
	case st.Status == "IN_PROGRESS":
		return VideoStatus{State: VideoProcessing}, nil
	case st.Status != "COMPLETED": // IN_QUEUE and anything undocumented
		return VideoStatus{State: VideoPending}, nil
	case st.Error != "":
		return VideoStatus{State: VideoFailed, FailureCode: cmp.Or(st.ErrorType, "fal_error"), FailureMessage: st.Error}, nil
	}
	var res struct {
		Video struct {
			URL string `json:"url"`
		} `json:"video"`
	}
	if err := f.get(ctx, "/requests/"+url.PathEscape(id), &res); err != nil {
		return VideoStatus{}, err
	}
	if res.Video.URL == "" {
		return VideoStatus{}, fmt.Errorf("fal request %s completed without a video", id)
	}
	return VideoStatus{State: VideoCompleted, VideoURL: res.Video.URL}, nil
}

// Download fetches the output from fal's CDN into our storage (the Runner stores it as a Take). The key is not sent: the
// URL may be on any host.
func (f *Fal) Download(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("download video: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (f *Fal) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.base()+"/"+falApp+path, nil)
	if err != nil {
		return err
	}
	return f.do(req, out, false, nil)
}

// do sends req with the key and the storage opt-out, and decodes the answer. Only the paid submit (paid=true) turns
// transport failures into ErrAmbiguous. hide are presigned URLs to cut from any response quoted in an error, because the
// error is stored on the Render Job.
func (f *Fal) do(req *http.Request, out any, paid bool, hide []string) error {
	req.Header.Set("Authorization", "Key "+f.APIKey)
	req.Header.Set("X-Fal-Store-IO", "0")
	resp, err := f.HTTP.Do(req)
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
	for _, u := range hide {
		body = bytes.ReplaceAll(body, []byte(u), []byte("<presigned URL>"))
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
