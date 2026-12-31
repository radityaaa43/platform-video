package provider

import (
	"context"
	"sync"
)

// The two things Automated QC judges (ADR 0011).
const (
	QCTake         = "take"
	QCVideoVersion = "video_version"
)

// QCRequest asks for a PASS or FAIL on each of Aspects, the critical gate that applies to the subject: a Take (ID is its
// Take ID) or a Video Version (ID is its Video Version ID).
type QCRequest struct {
	Subject string
	ID      int64
	Aspects []string
	// Media samples what is judged. Only a Provider that looks at the media calls it, so the Fake never runs FFmpeg.
	Media func(context.Context) (QCMedia, error)
	// Sending, when set, gets the estimate just before a paid send and may stop it with an error: the caller records the
	// estimate first, so no failure after the send hides the call. A Provider that is not paid (the Fake) never calls it.
	Sending func(ctx context.Context, estimatedMicros int64) error
}

// QCMedia is what a vision Provider judges: JPEG frames spread over the Take or Video Version, in order, and the line
// spoken on camera for lip-sync, empty when lip-sync is not asked. A Take comes with JPEGs of what it must match: the
// Character's master portrait and the SKU's reference, each nil when there is none.
type QCMedia struct {
	Frames            [][]byte
	Portrait, Product []byte
	Footage           bool // a Real Footage clip: its licensed actor is not the Character, so no portrait is expected
	Transcript        string
}

// QCVerdict is a QC Provider's answer: PASS or FAIL by aspect, and the reason it gave for each (none from the Fake).
// Held are the aspects it could not verify from the media; they get no verdict and wait for a QC Reviewer. CostMicros is
// what the call cost, priced from the usage the Provider reported; it comes with ErrRejected too when the answer was paid.
type QCVerdict struct {
	Results, Reasons map[string]string
	Held             []string
	CostMicros       int64
}

// QCProvider is the Automated QC Provider: it judges the same critical gate a QC Reviewer does and answers PASS or FAIL
// per aspect. Its answer is untrusted input: the caller checks it covers exactly the aspects asked.
type QCProvider interface {
	Name() string
	Review(context.Context, QCRequest) (QCVerdict, error)
}

// FakeQC answers PASS for every aspect, except the ones Failing names for a request. Failing may be nil.
type FakeQC struct {
	// Failing returns the aspects of a request to FAIL; it runs under the Fake's lock, once per Review.
	Failing func(QCRequest) []string

	mu    sync.Mutex
	calls []QCRequest
}

func (f *FakeQC) Name() string { return "fake" }

// Calls are the requests made so far, oldest first.
func (f *FakeQC) Calls() []QCRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]QCRequest(nil), f.calls...)
}

func (f *FakeQC) Review(_ context.Context, r QCRequest) (QCVerdict, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r)
	out := make(map[string]string, len(r.Aspects))
	for _, a := range r.Aspects {
		out[a] = "PASS"
	}
	if f.Failing != nil {
		for _, a := range f.Failing(r) {
			out[a] = "FAIL"
		}
	}
	return QCVerdict{Results: out}, nil
}
