package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// qcRequest asks for the gate of an imported talking clip, which has no portrait to match, with two sampled frames and the spoken line.
func qcRequest(frames ...[]byte) QCRequest {
	return QCRequest{Subject: QCTake, ID: 41, Aspects: []string{"identity", "anatomy", "lip_sync"},
		Media: func(context.Context) (QCMedia, error) {
			return QCMedia{Frames: frames, Footage: true, Transcript: "Kulit kering terus? Coba Serum Rose."}, nil
		}}
}

// Automated QC sends one Messages API request to the pinned model: every sampled frame as a base64 JPEG image block, in
// order, then the text that names each aspect asked and the spoken line for lip-sync, with a JSON schema that requires
// exactly those aspects, each PASS, FAIL or CANNOT_VERIFY. Each PASS or FAIL comes back with its reason; an aspect Claude
// cannot verify gets no verdict and is held for a QC Reviewer.
func TestClaudeQCJudgesTheFramesPerAspectAndReturnsEachReason(t *testing.T) {
	type block struct {
		Type   string `json:"type"`
		Text   string `json:"text"`
		Source struct {
			Type      string `json:"type"`
			MediaType string `json:"media_type"`
			Data      string `json:"data"`
		} `json:"source"`
	}
	var body struct {
		Model        string `json:"model"`
		OutputConfig struct {
			Format struct {
				Type   string `json:"type"`
				Schema struct {
					Properties map[string]any `json:"properties"`
					Required   []string       `json:"required"`
				} `json:"schema"`
			} `json:"format"`
		} `json:"output_config"`
		Messages []struct {
			Role    string  `json:"role"`
			Content []block `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("unexpected request %s %v", r.URL, r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Write([]byte(claudeAnswer("end_turn", `{"identity":{"reason":"Wajah konsisten.","result":"PASS"},`+
			`"anatomy":{"reason":"Tangan kiri tampak memiliki enam jari.","result":"FAIL"},`+
			`"lip_sync":{"reason":"Tanpa suara, sinkronisasi bibir tidak bisa dipastikan.","result":"CANNOT_VERIFY"}}`)))
	}))
	defer srv.Close()
	first, second := []byte("\xff\xd8frame-1"), []byte("\xff\xd8frame-2")

	v, err := (ClaudeQC{&Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}}).Review(context.Background(), qcRequest(first, second))
	if err != nil {
		t.Fatal(err)
	}
	if body.Model != "claude-opus-5-5" || body.OutputConfig.Format.Type != "json_schema" || len(body.Messages) != 1 || len(body.Messages[0].Content) != 3 {
		t.Fatalf("request %+v", body)
	}
	for i, want := range [][]byte{first, second} {
		b := body.Messages[0].Content[i]
		got, _ := base64.StdEncoding.DecodeString(b.Source.Data)
		if b.Type != "image" || b.Source.Type != "base64" || b.Source.MediaType != "image/jpeg" || !bytes.Equal(got, want) {
			t.Errorf("block %d: %+v", i, b)
		}
	}
	text := body.Messages[0].Content[2]
	for _, want := range []string{"identity", "anatomy", "lip_sync", "Kulit kering terus? Coba Serum Rose.", "Indonesian", "CANNOT_VERIFY, never PASS"} {
		if text.Type != "text" || !strings.Contains(text.Text, want) {
			t.Errorf("the text lacks %q:\n%s", want, text.Text)
		}
	}
	if strings.Contains(text.Text, "sku_colour_logo") {
		t.Errorf("the text asks for an aspect that was not asked:\n%s", text.Text)
	}
	req := slices.Sorted(slices.Values(body.OutputConfig.Format.Schema.Required))
	if !slices.Equal(req, []string{"anatomy", "identity", "lip_sync"}) || len(body.OutputConfig.Format.Schema.Properties) != 3 {
		t.Errorf("schema requires %v of %v", req, body.OutputConfig.Format.Schema.Properties)
	}

	result, _ := json.Marshal(body.OutputConfig.Format.Schema.Properties["anatomy"])
	if !strings.Contains(string(result), `"enum":["PASS","FAIL","CANNOT_VERIFY"]`) {
		t.Errorf("an aspect's schema %s", result)
	}

	if v.Results["identity"] != "PASS" || v.Results["anatomy"] != "FAIL" || len(v.Results) != 2 || !slices.Equal(v.Held, []string{"lip_sync"}) ||
		v.Reasons["anatomy"] != "Tangan kiri tampak memiliki enam jari." || v.Reasons["identity"] != "Wajah konsisten." {
		t.Errorf("verdict %+v", v)
	}
}

// The Take is judged against what it must match: the Character's master portrait and the SKU's reference go first, each
// behind its own label, and the text says which aspect each decides. An aspect whose reference is missing cannot be PASS.
func TestClaudeQCJudgesIdentityAndProductAgainstTheirReferences(t *testing.T) {
	var body struct {
		Messages []struct {
			Content []struct {
				Type   string `json:"type"`
				Text   string `json:"text"`
				Source struct {
					Data []byte `json:"data"`
				} `json:"source"`
			} `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Write([]byte(claudeAnswer("end_turn", `{"identity":{"reason":"Sama.","result":"PASS"},"sku_colour_logo":{"reason":"Sama.","result":"PASS"}}`)))
	}))
	defer srv.Close()
	var held []string
	ask := func(m QCMedia) (order []string, text string) {
		t.Helper()
		body.Messages = nil
		r := QCRequest{Subject: QCTake, ID: 41, Aspects: []string{"identity", "sku_colour_logo"}, Media: func(context.Context) (QCMedia, error) { return m, nil }}
		v, err := (ClaudeQC{&Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}}).Review(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		held = v.Held
		for _, b := range body.Messages[0].Content {
			if b.Type == "image" {
				order = append(order, string(b.Source.Data))
			} else {
				order = append(order, "text")
				text = b.Text
			}
		}
		return order, text
	}

	order, text := ask(QCMedia{Frames: [][]byte{[]byte("frame")}, Portrait: []byte("portrait"), Product: []byte("product")})
	if !slices.Equal(order, []string{"text", "product", "text", "portrait", "text", "frame", "text"}) {
		t.Errorf("content order %v", order)
	}
	if strings.Contains(text, "No reference") || held != nil {
		t.Errorf("the text misses a reference that was sent:\n%s", text)
	}
	order, text = ask(QCMedia{Frames: [][]byte{[]byte("frame")}, Portrait: []byte("portrait")})
	if !slices.Equal(order, []string{"text", "portrait", "text", "frame", "text"}) || !strings.Contains(text, "No reference of the product was sent, so sku_colour_logo is CANNOT_VERIFY, never PASS") {
		t.Errorf("without a product reference: %v\n%s", order, text)
	}
	if !slices.Equal(held, []string{"sku_colour_logo"}) { // Claude answered PASS all the same
		t.Errorf("held %v, want the aspect with no reference", held)
	}
	if _, text = ask(QCMedia{Frames: [][]byte{[]byte("frame")}, Product: []byte("product"), Footage: true}); held != nil || strings.Contains(text, "the character") {
		t.Errorf("a Real Footage clip is held to the Character: %v\n%s", held, text)
	}
}

// Nothing is sent when the media cannot be sampled or the estimate is above PROVIDER_MAX_CALL_USD (ADR-0015). A paid
// answer with no verdict in it (a refusal, text that is not the JSON shape) is refused, never retried.
func TestClaudeQCRefusesWithoutSendingOrWhenTheAnswerHoldsNoVerdict(t *testing.T) {
	sent := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent++
		w.Write([]byte(claudeAnswer("refusal", "")))
	}))
	defer srv.Close()
	c := ClaudeQC{&Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}}

	broken := qcRequest()
	broken.Media = func(context.Context) (QCMedia, error) { return QCMedia{}, errors.New("ffmpeg: no video") }
	if _, err := c.Review(context.Background(), broken); err == nil || sent != 0 {
		t.Errorf("unsampled media: %v, sent %d", err, sent)
	}
	if _, err := c.Review(context.Background(), qcRequest()); !errors.Is(err, ErrRejected) || sent != 0 {
		t.Errorf("no frame: %v, sent %d", err, sent)
	}
	capped := ClaudeQC{&Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client(), MaxCallMicros: 100_000}} // US$0.10
	if _, err := capped.Review(context.Background(), qcRequest([]byte("\xff\xd8"))); !errors.Is(err, ErrRejected) ||
		!strings.Contains(err.Error(), "PROVIDER_MAX_CALL_USD") || sent != 0 {
		t.Errorf("over the ceiling: %v, sent %d", err, sent)
	}
	// Only a call that is sent is announced, with its estimate first; a paid refusal still says what it cost (ticket #233).
	var estimates []int64
	paid := qcRequest([]byte("\xff\xd8"))
	paid.Sending = func(_ context.Context, est int64) error {
		if sent != 0 {
			t.Error("announced after the send")
		}
		estimates = append(estimates, est)
		return nil
	}
	if _, err := capped.Review(context.Background(), paid); !errors.Is(err, ErrRejected) || len(estimates) != 0 {
		t.Errorf("over the ceiling: %v, announced %v", err, estimates)
	}
	v, err := c.Review(context.Background(), paid)
	if !errors.Is(err, ErrRejected) || sent != 1 || len(estimates) != 1 || estimates[0] < 16000*20 {
		t.Errorf("a refusal: %v, sent %d, announced %v", err, sent, estimates)
	}
	if v.CostMicros != 1200*4+900*20 {
		t.Errorf("a paid refusal cost %d micros, want the reported usage priced", v.CostMicros)
	}
}
