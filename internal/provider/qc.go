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
}

// QCProvider is the Automated QC Provider: it judges the same critical gate a QC Reviewer does and answers PASS or FAIL
// per aspect. Its answer is untrusted input: the caller checks it covers exactly the aspects asked.
type QCProvider interface {
	Name() string
	Review(context.Context, QCRequest) (map[string]string, error)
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

func (f *FakeQC) Review(_ context.Context, r QCRequest) (map[string]string, error) {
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
	return out, nil
}
