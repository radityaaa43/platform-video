package provider

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"sync"
)

const (
	fakeKeyframeMicros     = 40_000 // US$0.04 per still
	fakeActionMicrosPerSec = 50_000 // US$0.05 per second of action video
)

// fakeVendor is the Provider side of a fake: it starts one generation per idempotency key, like a vendor that honors
// Idempotency-Key, and answers status by external ID. Mode and the Ambiguous set let a test make a submit time out after
// the vendor accepted it, so reconciliation can be proven to find the work instead of starting it again.
type fakeVendor struct {
	prefix string

	mu          sync.Mutex
	mode        FakeMode
	ambiguous   map[string]bool // keys whose submit times out once, after the vendor accepted them
	rejected    map[string]bool // keys the vendor refuses
	lost        map[string]bool // keys whose submit times out once, before the vendor received them
	calls       int
	generations int
	ids         map[string]string // idempotency key -> external ID
	polled      map[string]bool   // external ID -> has been polled once (the first poll says "processing")
	costs       map[string]int64  // external ID -> cost
	durations   map[string]int64  // external ID -> duration
}

func (v *fakeVendor) submit(key string, cost, durationMs int64) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.mode == FakeReject || v.rejected[key] {
		return "", fmt.Errorf("%w: fake rejection", ErrRejected)
	}
	v.calls++
	if v.lost[key] {
		delete(v.lost, key)
		return "", fmt.Errorf("%w: fake timeout before delivery", ErrAmbiguous)
	}
	if v.ids == nil {
		v.ids, v.polled, v.costs, v.durations = map[string]string{}, map[string]bool{}, map[string]int64{}, map[string]int64{}
	}
	id, seen := v.ids[key]
	if !seen {
		v.generations++
		id = fmt.Sprintf("%s-%d", v.prefix, v.generations)
		v.ids[key], v.costs[id], v.durations[id] = id, cost, durationMs
	}
	if v.mode == FakeAmbiguous || v.ambiguous[key] {
		delete(v.ambiguous, key)
		return "", fmt.Errorf("%w: fake timeout after submit", ErrAmbiguous)
	}
	return id, nil
}

func (v *fakeVendor) find(key string) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	id, ok := v.ids[key]
	return id, ok
}

func (v *fakeVendor) status(id string) VideoStatus {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.polled[id] {
		v.polled[id] = true
		return VideoStatus{State: VideoProcessing}
	}
	return VideoStatus{State: VideoCompleted, VideoURL: "fake://" + id, DurationMs: v.durations[id], CostMicros: v.costs[id], CostSource: "provider"}
}

// Reject makes the vendor refuse key.
func (v *fakeVendor) Reject(key string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.rejected == nil {
		v.rejected = map[string]bool{}
	}
	v.rejected[key] = true
}

// LostOnce makes the submit of key time out once without the vendor ever receiving it.
func (v *fakeVendor) LostOnce(key string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.lost == nil {
		v.lost = map[string]bool{}
	}
	v.lost[key] = true
}

// SetMode changes how later submits answer; AmbiguousOnce makes the submit of key time out once after the vendor accepted it.
func (v *fakeVendor) SetMode(m FakeMode) { v.mu.Lock(); v.mode = m; v.mu.Unlock() }
func (v *fakeVendor) AmbiguousOnce(key string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.ambiguous == nil {
		v.ambiguous = map[string]bool{}
	}
	v.ambiguous[key] = true
}

// Calls and Generations let tests prove no double submit and no double generation.
func (v *fakeVendor) Calls() int       { v.mu.Lock(); defer v.mu.Unlock(); return v.calls }
func (v *fakeVendor) Generations() int { v.mu.Lock(); defer v.mu.Unlock(); return v.generations }

// FakeKeyframes is the default keyframe still Provider for tests and development. It charges nothing real.
type FakeKeyframes struct{ fakeVendor }

func NewFakeKeyframes() *FakeKeyframes { return &FakeKeyframes{fakeVendor{prefix: "fake-still"}} }

func (*FakeKeyframes) Name() string                          { return "fake" }
func (*FakeKeyframes) EstimateKeyframeMicros(Keyframe) int64 { return fakeKeyframeMicros }
func (f *FakeKeyframes) SubmitKeyframe(_ context.Context, k Keyframe) (string, error) {
	return f.submit(k.IdempotencyKey, fakeKeyframeMicros, 0)
}
func (f *FakeKeyframes) Find(_ context.Context, key string) (string, bool, error) {
	id, ok := f.find(key)
	return id, ok, nil
}
func (f *FakeKeyframes) Status(_ context.Context, id string) (VideoStatus, error) {
	return f.status(id), nil
}
func (*FakeKeyframes) Download(_ context.Context, url string) ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 8, 8)))
	return append(b.Bytes(), []byte(url)...), err // a valid PNG; the URL after it makes each still's bytes differ
}

// FakeActions is the default image-to-video and Motion Transfer Provider for tests and development.
type FakeActions struct{ fakeVendor }

func NewFakeActions() *FakeActions { return &FakeActions{fakeVendor{prefix: "fake-action"}} }

func (*FakeActions) Name() string { return "fake" }
func (*FakeActions) EstimateActionMicros(a ActionVideo) int64 {
	return int64(a.DurationSeconds) * fakeActionMicrosPerSec
}
func (f *FakeActions) SubmitAction(_ context.Context, a ActionVideo) (string, error) {
	return f.submit(a.IdempotencyKey, f.EstimateActionMicros(a), int64(a.DurationSeconds)*1000)
}
func (f *FakeActions) Find(_ context.Context, key string) (string, bool, error) {
	id, ok := f.find(key)
	return id, ok, nil
}
func (f *FakeActions) Status(_ context.Context, id string) (VideoStatus, error) {
	return f.status(id), nil
}
func (*FakeActions) Download(_ context.Context, url string) ([]byte, error) {
	return fakeClip("fake action video " + url)
}

// FakeTalking is the default Talking Video Provider of automatic production for tests and development. It starts one
// generation per idempotency key and answers Find, so a timed-out submit is reconciled, never repeated.
type FakeTalking struct {
	fakeVendor
	sent map[string]TalkingVideo // idempotency key -> the last request
}

func NewFakeTalking() *FakeTalking {
	return &FakeTalking{fakeVendor: fakeVendor{prefix: "fake-talking"}}
}

func (*FakeTalking) Name() string { return "fake" }
func (*FakeTalking) EstimateVideoMicros(v TalkingVideo) int64 {
	return microsFor(v.AudioDurationMs, fakeVideoMicrosPerSec, 1000)
}
func (f *FakeTalking) Submit(_ context.Context, v TalkingVideo) (string, error) {
	f.mu.Lock()
	if f.sent == nil {
		f.sent = map[string]TalkingVideo{}
	}
	f.sent[v.IdempotencyKey] = v
	f.mu.Unlock()
	return f.submit(v.IdempotencyKey, f.EstimateVideoMicros(v), v.AudioDurationMs)
}

// Sent is the last request submitted under an idempotency key.
func (f *FakeTalking) Sent(key string) TalkingVideo {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sent[key]
}
func (f *FakeTalking) Find(_ context.Context, key string) (string, bool, error) {
	id, ok := f.find(key)
	return id, ok, nil
}
func (f *FakeTalking) Status(_ context.Context, id string) (VideoStatus, error) {
	return f.status(id), nil
}
func (*FakeTalking) Download(_ context.Context, url string) ([]byte, error) {
	return fakeClip("fake talking video " + url)
}

var (
	clipOnce sync.Once
	clipMP4  []byte
	clipErr  error
)

// fakeClip is a real MP4 (2 s, 90x160, H.264, no sound) for a fake video Provider to deliver, so assembly has something to
// cut. FFmpeg makes it once per process; a "free" box after it carries tag, so each Take's bytes differ and still play.
func fakeClip(tag string) ([]byte, error) {
	clipOnce.Do(func() {
		f, err := os.CreateTemp("", "fake-clip-*.mp4")
		if err != nil {
			clipErr = err
			return
		}
		f.Close()
		defer os.Remove(f.Name())
		if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=90x160:rate=30:duration=2",
			"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-f", "mp4", f.Name()).CombinedOutput(); err != nil {
			clipErr = fmt.Errorf("the fake video Providers need FFmpeg to make a clip: %w: %s", err, out)
			return
		}
		clipMP4, clipErr = os.ReadFile(f.Name())
	})
	if clipErr != nil {
		return nil, clipErr
	}
	box := binary.BigEndian.AppendUint32(nil, uint32(8+len(tag)))
	box = append(box, "free"...)
	return append(append(bytes.Clone(clipMP4), box...), tag...), nil
}
