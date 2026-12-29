package provider

import (
	"errors"
	"net/http"
	"testing"
)

func TestClassifyFailureCode(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   string
	}{
		{400, `{"error":{"code":"moderation_blocked"}}`, "content_refused"},
		{422, `{"detail":[{"type":"content_policy_violation"}]}`, "content_refused"},
		{400, `{"error":{"message":"Output blocked by content filtering policy"}}`, "content_refused"},
		{429, ``, "rate_limited"},
		{429, `{"error":{"code":"insufficient_quota"}}`, "configuration"},
		{401, `{"detail":{"status":"quota_exceeded"}}`, "configuration"},
		{401, ``, "configuration"},
		{402, ``, "configuration"},
		{403, ``, "configuration"},
		{400, `{"error":"bad size"}`, "rejected"},
		{404, ``, "rejected"},
	} {
		err := classify(&http.Response{StatusCode: c.status}, []byte(c.body))
		if !errors.Is(err, ErrRejected) || FailureCode(err) != c.want {
			t.Errorf("HTTP %d %s: code %q, err %v; want %q", c.status, c.body, FailureCode(err), err, c.want)
		}
	}
	for _, status := range []int{http.StatusConflict, 500} {
		if err := classify(&http.Response{StatusCode: status}, nil); !errors.Is(err, ErrAmbiguous) || errors.Is(err, ErrRejected) {
			t.Errorf("HTTP %d: %v, want ambiguous", status, err)
		}
	}
}

func TestPublicFailureCode(t *testing.T) {
	for _, c := range []struct{ status, stored, step, provider, want string }{
		{"failed", "content_refused", "keyframe", "openai", "content_refused"},
		{"failed", "cost_ceiling", "keyframe", "openai", "cost_ceiling"},
		{"failed", "rejected", "keyframe", "openai", "rejected"},
		{"failed", "moderation_rejected", "talking_video", "heygen", "content_refused"},
		{"failed", "MOVIO_PAYMENT_INSUFFICIENT_CREDIT", "talking_video", "heygen", "configuration"},
		{"failed", "Vendor said: secret", "talking_video", "heygen", "failed"},
		{"failed", "", "keyframe", "openai", "failed"},
		{"cancelled", "assignment_revoked", "keyframe", "openai", "assignment_revoked"},
		{"needs_reconciliation", "", "keyframe", "openai", "needs_operator"},
		{"needs_reconciliation", "", "image_to_video", "fal", "needs_operator"},
		{"needs_reconciliation", "", "voice", "fake", "needs_operator"},
		{"needs_reconciliation", "", "talking_video", "heygen", "checking"},
		{"succeeded", "", "keyframe", "openai", ""},
	} {
		if got := PublicFailureCode(c.status, c.stored, c.step, c.provider); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}
