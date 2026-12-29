package provider

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"strings"

	"github.com/radityaaa43/platform-video/internal/storage"
)

// OpenAI is the keyframe still adapter: OpenAI Images, the edit endpoint (POST /v1/images/edits) with the still's
// reference images (Workflow V2 Step 08), or the generation endpoint for a text-to-image portrait (Step 02). The answer is the still itself, so the Runner stores it in the same call
// (production.StillMaker), as it does speech. The API has no idempotency key and keeps no result to look up, so a send
// that may have reached OpenAI is ErrAmbiguous: an operator settles it (provider-check resolve), and nothing here
// retries it.
type OpenAI struct {
	APIKey  string
	BaseURL string // default https://api.openai.com
	HTTP    *http.Client
	// Storage, when set, holds the reference images under the keys a Keyframe names (the worker); without it they are
	// file paths (provider-check).
	Storage storage.Storage
}

// OpenAIImageModel is the pinned dated snapshot (ADR-0015); the SOP's gpt-image-2 shuts down on 2027-02-10. Its list
// prices below turn the usage OpenAI reports into the actual cost, so a new pin changes them together.
const OpenAIImageModel = "gpt-image-2.6-sunburst"

const (
	openAIKeyframeSize = "1152x2048" // 9:16 at 2K, as the SOP sets
	PortraitStillSize  = "1536x2048" // 3:4 at 2K, the master portrait and its angles
	openAIQuality      = "medium"
	openAIMaxImages    = 16 // the edit endpoint's limit on reference images
	// gpt-image-2.6 list prices per token, https://developers.openai.com/api/docs/pricing (checked 2026-12-20, see
	// docs/research/vendor-capabilities.md). Output text tokens, if any are reported, are priced as image output.
	openAITextInMicrosPerToken   = 5  // US$5 per million text input tokens
	openAIImageInMicrosPerToken  = 8  // US$8 per million image input tokens
	openAIImageOutMicrosPerToken = 30 // US$30 per million image output tokens
	// shortcut: the estimate assumes these token counts (gpt-image-2's medium 1024x1536 price scaled to 1152x2048, and a
	// guess per high-fidelity input image); replace them with the usage of the first provider-check keyframe run.
	openAIOutTokensPerStill = 2_100
	// shortcut: the 1152x2048 figure above scaled by pixel area (3,145,728 / 2,359,296 = 4/3); OpenAI lists no price per
	// custom size. Replace it with the usage of a live portrait.
	openAIOutTokensPerPortrait = 2_800
	openAIInTokensPerImage     = 1_600
)

func (o *OpenAI) Name() string { return "openai" }

// EstimateKeyframeMicros prices one still from its size, its prompt (its bytes standing in for tokens) and its reference
// images; before the references are known (the plan's estimate) it counts the template's three: identity, room and
// product. A 3:4 still has more output tokens.
func (o *OpenAI) EstimateKeyframeMicros(k Keyframe) int64 {
	images := int64(max(len(k.References), 3))
	if k.TextToImage && len(k.References) == 0 {
		images = 0
	}
	out := int64(openAIOutTokensPerStill)
	if k.Size == PortraitStillSize {
		out = openAIOutTokensPerPortrait
	}
	return int64(len(k.Prompt))*openAITextInMicrosPerToken + images*openAIInTokensPerImage*openAIImageInMicrosPerToken +
		out*openAIImageOutMicrosPerToken
}

// MakeKeyframe sends one edit, or one generation, and returns the still with the cost of the usage OpenAI reports. A
// reference that cannot be read, or more or fewer than an edit takes, refuses the still before anything is sent.
func (o *OpenAI) MakeKeyframe(ctx context.Context, k Keyframe) (Still, error) {
	fields := map[string]string{"model": OpenAIImageModel, "prompt": k.Prompt, "size": cmp.Or(k.Size, openAIKeyframeSize), "quality": openAIQuality}
	var body bytes.Buffer
	path, contentType := "/v1/images/generations", "application/json"
	var err error
	if k.TextToImage && len(k.References) == 0 {
		err = json.NewEncoder(&body).Encode(fields)
	} else {
		path = "/v1/images/edits"
		contentType, err = o.editBody(ctx, &body, fields, k.References)
	}
	if err != nil {
		return Still{}, err
	}
	base := o.BaseURL
	if base == "" {
		base = "https://api.openai.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, &body)
	if err != nil {
		return Still{}, err
	}
	req.Header.Set("Authorization", "Bearer "+o.APIKey)
	req.Header.Set("Content-Type", contentType)
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return Still{}, fmt.Errorf("%w: %v", ErrAmbiguous, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Still{}, fmt.Errorf("%w: reading the answer: %v", ErrAmbiguous, err)
	}
	if resp.StatusCode/100 != 2 {
		return Still{}, classify(resp, data)
	}
	var out struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
		} `json:"data"`
		Usage struct {
			InputTokens        int64 `json:"input_tokens"`
			InputTokensDetails struct {
				TextTokens int64 `json:"text_tokens"`
			} `json:"input_tokens_details"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return Still{}, fmt.Errorf("%w: unreadable answer: %v", ErrAmbiguous, err)
	}
	u := out.Usage
	cost := u.InputTokensDetails.TextTokens*openAITextInMicrosPerToken + (u.InputTokens-u.InputTokensDetails.TextTokens)*openAIImageInMicrosPerToken +
		u.OutputTokens*openAIImageOutMicrosPerToken
	var png []byte
	if len(out.Data) > 0 {
		png, err = base64.StdEncoding.DecodeString(out.Data[0].B64JSON)
	}
	if len(png) == 0 || err != nil {
		// Paid but unusable: the operator records the cost when settling the job.
		return Still{}, fmt.Errorf("%w: OpenAI answered without a still (usage US$%.4f, request %s)", ErrAmbiguous, float64(cost)/1e6, resp.Header.Get("x-request-id"))
	}
	return Still{PNG: png, CostMicros: cost}, nil
}

// editBody writes an edit's multipart form and returns its content type.
func (o *OpenAI) editBody(ctx context.Context, body *bytes.Buffer, fields map[string]string, refs []string) (string, error) {
	if n := len(refs); n == 0 || n > openAIMaxImages {
		return "", fmt.Errorf("%w: an edit takes 1 to %d reference images, not %d: nothing was sent", ErrRejected, openAIMaxImages, n)
	}
	mw := multipart.NewWriter(body)
	for name, v := range fields {
		if err := mw.WriteField(name, v); err != nil {
			return "", err
		}
	}
	for i, ref := range refs {
		data, err := o.read(ctx, ref)
		if err != nil {
			return "", fmt.Errorf("%w: reading reference image %d: %v: nothing was sent", ErrRejected, i+1, err)
		}
		// Each part names its image type: OpenAI refuses application/octet-stream.
		ct := http.DetectContentType(data)
		if !strings.HasPrefix(ct, "image/") {
			return "", fmt.Errorf("%w: reference image %d is %s, not an image: nothing was sent", ErrRejected, i+1, ct)
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="image[]"; filename="image-%d.%s"`, i+1, strings.TrimPrefix(ct, "image/")))
		h.Set("Content-Type", ct)
		part, err := mw.CreatePart(h)
		if err != nil {
			return "", err
		}
		if _, err := part.Write(data); err != nil {
			return "", err
		}
	}
	return mw.FormDataContentType(), mw.Close()
}

// errStillInOneCall answers the queue methods the Runner never calls on a StillMaker.
var errStillInOneCall = errors.New("openai answers with the still in one call (MakeKeyframe); there is no queued job")

func (o *OpenAI) SubmitKeyframe(context.Context, Keyframe) (string, error) {
	return "", fmt.Errorf("%w: %v", ErrRejected, errStillInOneCall)
}

// Find cannot reconcile: OpenAI has no idempotency key and keeps no result to look up. An operator settles the job
// (provider-check resolve); it is never sent again.
func (o *OpenAI) Find(context.Context, string) (string, bool, error) { return "", false, ErrNoLookup }

func (o *OpenAI) Status(context.Context, string) (VideoStatus, error) {
	return VideoStatus{}, errStillInOneCall
}

func (o *OpenAI) Download(context.Context, string) ([]byte, error) { return nil, errStillInOneCall }

func (o *OpenAI) read(ctx context.Context, path string) ([]byte, error) {
	if o.Storage == nil {
		return os.ReadFile(path)
	}
	r, err := o.Storage.Open(ctx, path, 0, -1)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
