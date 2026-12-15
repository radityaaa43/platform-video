package instagram

import (
	"context"
	"errors"
	"strconv"
	"sync"
)

// ErrRefused means Instagram refused the post and made none (a 4xx answer): nothing was published, so the intent fails and a
// person decides. Any other error from Send is an outcome nobody knows: the post may exist.
var ErrRefused = errors.New("instagram refused the post")

// PublishRequest is one Reel to post. OperationID is stable for the life of a Publication Intent: it is how the post is found
// again when the answer to Send was lost, because Instagram has no idempotency key of its own.
type PublishRequest struct {
	OperationID string
	VideoURI    string // where the platform stores the video; a live adapter must give Instagram a URL it can fetch
	Caption     string
	CoverMs     int
}

// PostStatus is what Instagram says about the post of an operation. Found is false when it holds none.
type PostStatus struct {
	Found     bool
	Ref       string // the reference Send returned
	Published bool
	Failed    bool   // Instagram could not process the video
	PostID    string // set once Published
}

// FakeReels is Instagram's Reels publishing in one process, for tests and the development server: no Meta call is made. Unlike a
// careful channel it does not deduplicate: every Send that reaches it makes a post, so a test sees any second send as a second
// post. The knobs make it lose an answer, refuse a post or take time to publish.
type FakeReels struct {
	mu        sync.Mutex
	posts     []*fakePost
	loseReply int
	drop      int
	refuse    int
	pending   int
	statusErr int
}

type fakePost struct {
	req       PublishRequest
	ref, post string
	polls     int
}

// LoseReplies makes the next n sends reach Instagram, which makes the post, and then fail on the way back: the caller sees an
// error and cannot tell.
func (f *FakeReels) LoseReplies(n int) { f.mu.Lock(); f.loseReply = n; f.mu.Unlock() }

// Drop makes the next n sends fail on the way there: Instagram never sees them, and the caller cannot tell that from a lost answer.
func (f *FakeReels) Drop(n int) { f.mu.Lock(); f.drop = n; f.mu.Unlock() }

// Refuse makes the next n sends fail with ErrRefused, making no post.
func (f *FakeReels) Refuse(n int) { f.mu.Lock(); f.refuse = n; f.mu.Unlock() }

// Processing makes every post answer "still processing" to its first n status checks.
func (f *FakeReels) Processing(n int) { f.mu.Lock(); f.pending = n; f.mu.Unlock() }

// StatusFails makes the next n status checks fail as if Instagram were unreachable.
func (f *FakeReels) StatusFails(n int) { f.mu.Lock(); f.statusErr = n; f.mu.Unlock() }

// Posts is how many posts Instagram holds for the operation: more than one is a double post.
func (f *FakeReels) Posts(operationID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, p := range f.posts {
		if p.req.OperationID == operationID {
			n++
		}
	}
	return n
}

// Total is how many posts Instagram holds.
func (f *FakeReels) Total() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.posts) }

var errUnreachable = errors.New("instagram: request failed")

func (f *FakeReels) Send(_ context.Context, token string, in PublishRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if token == "" || in.OperationID == "" || in.Caption == "" {
		return "", ErrRefused
	}
	if f.refuse > 0 {
		f.refuse--
		return "", ErrRefused
	}
	if f.drop > 0 {
		f.drop--
		return "", errUnreachable
	}
	n := strconv.Itoa(len(f.posts) + 1)
	f.posts = append(f.posts, &fakePost{req: in, ref: "container-" + n, post: "reel-" + n})
	if f.loseReply > 0 {
		f.loseReply--
		return "", errUnreachable
	}
	return "container-" + n, nil
}

func (f *FakeReels) Status(_ context.Context, token, operationID string) (PostStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if token == "" {
		return PostStatus{}, ErrRefused
	}
	if f.statusErr > 0 {
		f.statusErr--
		return PostStatus{}, errUnreachable
	}
	for _, p := range f.posts {
		if p.req.OperationID != operationID {
			continue
		}
		if p.polls++; p.polls <= f.pending {
			return PostStatus{Found: true, Ref: p.ref}, nil
		}
		return PostStatus{Found: true, Ref: p.ref, Published: true, PostID: p.post}, nil
	}
	return PostStatus{}, nil
}
