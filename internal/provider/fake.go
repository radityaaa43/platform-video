package provider

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// FakeMode selects how the Fake Provider answers a submit.
type FakeMode int

const (
	FakeOK        FakeMode = iota
	FakeAmbiguous          // accepts the work, then the caller sees a timeout
	FakeReject
)

// Fake is the default Provider for tests and provider-check. It charges nothing
// real; its costs use the same unit rates as the live adapters' defaults.
type Fake struct {
	Mode FakeMode

	mu          sync.Mutex
	calls       int               // requests that reached the fake vendor
	generations int               // distinct paid generations started
	videos      map[string]string // idempotency key -> video id
	durations   map[string]int64  // video id -> duration
}

const (
	fakeVoiceMicrosPerKChar = 80_000  // US$0.08 per 1K characters
	fakeVideoMicrosPerSec   = 100_000 // US$0.10 per second
	fakeScriptBaseMicros    = 20_000  // US$0.02 per draft
	fakeScriptVariantMicros = 10_000  // plus US$0.01 per Variant
	fakeCaptionMicros       = 5_000   // US$0.005 per caption
	fakeTraitsMicros        = 10_000  // US$0.01 per trait extraction
)

func (f *Fake) Name() string { return "fake" }

func (f *Fake) EstimateTraitsMicros(TraitRequest) int64 { return fakeTraitsMicros }

// ExtractTraits writes the same Step 02 description for every photo.
func (f *Fake) ExtractTraits(ctx context.Context, r TraitRequest) (Traits, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject {
		return Traits{}, fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	f.generations++
	if f.Mode == FakeAmbiguous {
		return Traits{}, fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	return Traits{Description: "A portrait of a 30-year-old person in a studio photography setup with flash lighting and a white background, " +
		"high-realism, 8K, shallow depth of field. Even medium skin tone with visible pores, dark brown eyes, short black hair.",
		CostMicros: fakeTraitsMicros}, nil
}

// Calls and Generations let tests prove no double submit and no double generation.
func (f *Fake) Calls() int       { f.mu.Lock(); defer f.mu.Unlock(); return f.calls }
func (f *Fake) Generations() int { f.mu.Lock(); defer f.mu.Unlock(); return f.generations }

func (f *Fake) EstimateVoiceMicros(s Speech) int64 {
	return microsFor(int64(len([]rune(s.Text))), fakeVoiceMicrosPerKChar, 1000)
}

func (f *Fake) Synthesize(ctx context.Context, s Speech) (Audio, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject {
		return Audio{}, fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	f.generations++
	if f.Mode == FakeAmbiguous {
		return Audio{}, fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	ms := max(int64(len(strings.Fields(s.Text)))*400, 1000) // ~150 words per minute
	return Audio{WAV: toneWAV(ms), DurationMs: ms, CostMicros: f.EstimateVoiceMicros(s), CostSource: "provider"}, nil
}

func (f *Fake) EstimateVideoMicros(v TalkingVideo) int64 {
	return microsFor(v.AudioDurationMs, fakeVideoMicrosPerSec, 1000)
}

func (f *Fake) Submit(ctx context.Context, v TalkingVideo) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject {
		return "", fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	if f.videos == nil {
		f.videos, f.durations = map[string]string{}, map[string]int64{}
	}
	id, seen := f.videos[v.IdempotencyKey]
	if !seen { // a vendor honoring Idempotency-Key starts one generation per key
		f.generations++
		id = fmt.Sprintf("fake-video-%d", f.generations)
		f.videos[v.IdempotencyKey], f.durations[id] = id, v.AudioDurationMs
	}
	if f.Mode == FakeAmbiguous {
		return "", fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	return id, nil
}

func (f *Fake) Status(ctx context.Context, id string) (VideoStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ms := f.durations[id]
	return VideoStatus{State: VideoCompleted, VideoURL: "fake://" + id, DurationMs: ms,
		CostMicros: microsFor(ms, fakeVideoMicrosPerSec, 1000), CostSource: "estimate"}, nil
}

func (f *Fake) Download(ctx context.Context, url string) ([]byte, error) {
	return []byte("fake video " + url), nil
}

func (f *Fake) EstimateScriptMicros(r ScriptRequest) int64 {
	return fakeScriptBaseMicros + int64(r.Variants)*fakeScriptVariantMicros
}

// PlanScript drafts a deterministic storyboard: the first offered Claim and Scene are used, each Variant's hook and
// CTA carry its number so they differ, and the three shared Shots are written once.
func (f *Fake) PlanScript(ctx context.Context, r ScriptRequest) (Script, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject {
		return Script{}, fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	f.generations++
	if f.Mode == FakeAmbiguous {
		return Script{}, fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	shot := func(role string, seconds int, audio, action, dialogue string) ScriptShot {
		s := ScriptShot{Role: role, Seconds: seconds, Framing: "medium", Action: action, Dialogue: dialogue, AudioMode: audio}
		if len(r.Scenes) > 0 {
			s.SceneVersionID = r.Scenes[0].VersionID
		}
		return s
	}
	result := shot("result_detail", 4, "voice_over", "Close-up kulit setelah pemakaian", r.CoreMessage)
	if len(r.Claims) > 0 {
		result.Dialogue = r.Claims[0].Text
		result.ClaimIDs = []int64{r.Claims[0].ID}
	}
	out := Script{
		Model: "fake-planner", CostMicros: f.EstimateScriptMicros(r), CostSource: "provider",
		Shared: []ScriptShot{
			shot("product_reveal", 4, "voice_over", "Produk tampil di meja", "Kenalan dengan produknya."),
			shot("demonstration", 6, "voice_over", "Presenter menunjukkan cara pakai", "Cukup tiga langkah."),
			result,
		},
	}
	for i := 1; i <= r.Variants; i++ {
		out.Variants = append(out.Variants, ScriptVariant{
			Hook: shot("hook", 3, "talking", "Presenter menyapa kamera", fmt.Sprintf("Hook %d: %s", i, r.CoreMessage)),
			CTA:  shot("cta", 3, "talking", "Presenter menunjuk ke bawah", fmt.Sprintf("CTA %d: %s", i, r.CTA)),
		})
	}
	return out, nil
}

func (f *Fake) EstimateCaptionMicros(CaptionRequest) int64 { return fakeCaptionMicros }

// WriteCaption drafts a deterministic caption: the core message, the first offered Claim (cited by ID) and the CTA.
func (f *Fake) WriteCaption(ctx context.Context, r CaptionRequest) (Caption, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject {
		return Caption{}, fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	f.generations++
	if f.Mode == FakeAmbiguous {
		return Caption{}, fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	out := Caption{Text: r.CoreMessage, Model: "fake-captioner", CostMicros: fakeCaptionMicros, CostSource: "provider"}
	if len(r.Claims) > 0 {
		out.Text += ". " + r.Claims[0].Text
		out.ClaimIDs = []int64{r.Claims[0].ID}
	}
	if r.CTA != "" {
		out.Text += ". " + r.CTA
	}
	return out, nil
}

// EstimateKeyframeMicros and EstimateActionMicros price automatic production at the fake still and action rates.
func (*Fake) EstimateKeyframeMicros(Keyframe) int64 { return fakeKeyframeMicros }
func (*Fake) EstimateActionMicros(a ActionVideo) int64 {
	return int64(a.DurationSeconds) * fakeActionMicrosPerSec
}

// fakeVoicePromptMicros is the fake price of one Step 04 voice description: US$0.01.
const fakeVoicePromptMicros = 10_000

// fakeVoiceDescription is the voice description the fake vision model always writes.
const fakeVoiceDescription = "A warm, friendly adult voice with a clear and natural tone, medium pitch and a relaxed conversational pace."

func (*Fake) EstimateVoicePromptMicros() int64 { return fakeVoicePromptMicros }

// WriteVoicePrompt writes a fixed voice description; like the vision model it refuses a request without the portrait.
func (f *Fake) WriteVoicePrompt(ctx context.Context, p VoicePrompt) (VoiceDescription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject || len(p.Image) == 0 {
		return VoiceDescription{}, fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	f.generations++
	if f.Mode == FakeAmbiguous {
		return VoiceDescription{}, fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	return VoiceDescription{Text: fakeVoiceDescription, CostMicros: fakeVoicePromptMicros}, nil
}

// EstimateVoiceDesignMicros prices a preview at the fake speech rate per preview character, as ElevenLabs charges.
func (f *Fake) EstimateVoiceDesignMicros(d VoiceDesign) int64 {
	return microsFor(int64(len([]rune(d.Text))), fakeVoiceMicrosPerKChar, 1000)
}

// DesignVoice answers with a tone WAV and a generated voice ID unique to the call.
func (f *Fake) DesignVoice(ctx context.Context, d VoiceDesign) (VoicePreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject {
		return VoicePreview{}, fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	f.generations++
	if f.Mode == FakeAmbiguous {
		return VoicePreview{}, fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	return VoicePreview{Audio: toneWAV(int64(1000 + 100*f.generations)), MediaType: "audio/wave", GeneratedVoiceID: fmt.Sprintf("fakegen%d", f.generations),
		CostMicros: f.EstimateVoiceDesignMicros(d), CostSource: "provider"}, nil
}

// CreateVoice names the fake vendor voice after the generated voice ID it was created from.
func (f *Fake) CreateVoice(ctx context.Context, name, description, generatedVoiceID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Mode == FakeReject {
		return "", fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	f.calls++
	return "fakevoice-" + generatedVoiceID, nil
}
