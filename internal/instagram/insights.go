package instagram

import (
	"context"
	"errors"
	"sync"
)

// Insight is one metric of a media as GET /{ig-media-id}/insights reports it: a name and the lifetime total of its single value
// (data[].name and data[].values[0].value of the documented response). Names are the platform's metric names; a live adapter maps
// the ones Instagram spells differently (its "saved" is the platform's "saves") and returns only what the API provides.
type Insight struct {
	Name  string
	Value int64
}

// defaultInsights is what a FakeInsights with no Default reads.
var defaultInsights = []Insight{{"views", 1200}, {"likes", 90}, {"comments", 12}, {"shares", 7}, {"saves", 31}}

// FakeInsights is Instagram's Insights in one process, for tests and the development server: no Meta call is made. It reads the
// same numbers every time and counts the reads of each media so a test sees a second read as one.
type FakeInsights struct {
	// Default is what every media reads as; nil reads as a set of the five counts. An adapter returns only what it supports, so a
	// metric left out is not read at all.
	Default []Insight

	mu    sync.Mutex
	calls map[string]int
	fail  int
}

// Fail makes the next n reads fail as if Instagram were unreachable. The error carries the token it was called with, as a careless
// client's might, so a test sees that nothing stores it.
func (f *FakeInsights) Fail(n int) { f.mu.Lock(); f.fail = n; f.mu.Unlock() }

// Calls is how many reads a media had, failed ones included.
func (f *FakeInsights) Calls(mediaID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[mediaID]
}

// Total is how many reads there were of any media.
func (f *FakeInsights) Total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		n += c
	}
	return n
}

func (*FakeInsights) Name() string { return "fake" }

func (f *FakeInsights) Insights(_ context.Context, token, mediaID string) ([]Insight, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[mediaID]++
	if token == "" {
		return nil, ErrRefused
	}
	if f.fail > 0 {
		f.fail--
		return nil, errors.New("instagram: insights request failed for token " + token)
	}
	if f.Default != nil {
		return f.Default, nil
	}
	return defaultInsights, nil
}
