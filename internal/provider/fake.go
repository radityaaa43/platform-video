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
)

func (f *Fake) Name() string { return "fake" }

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
	return Audio{WAV: SilentWAV(ms), DurationMs: ms, CostMicros: f.EstimateVoiceMicros(s), CostSource: "provider"}, nil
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
