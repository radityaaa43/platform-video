package provider

import (
	"errors"
	"fmt"
	"strings"
)

// The kinds of refusal. Each is an ErrRejected, so none is ever retried by itself.
var (
	ErrContentRefused = fmt.Errorf("%w: content refused", ErrRejected)
	ErrRateLimited    = fmt.Errorf("%w: rate limited", ErrRejected)
	ErrConfiguration  = fmt.Errorf("%w: key, account or quota problem", ErrRejected)
	ErrCostCeiling    = fmt.Errorf("%w: over the per-call ceiling", ErrRejected)
)

var refusalCodes = []struct {
	err  error
	code string
}{
	{ErrContentRefused, "content_refused"},
	{ErrRateLimited, "rate_limited"},
	{ErrConfiguration, "configuration"},
	{ErrCostCeiling, "cost_ceiling"},
}

// FailureCode is the code stored for a refused job; "rejected" is any other refusal.
func FailureCode(err error) string {
	for _, r := range refusalCodes {
		if errors.Is(err, r.err) {
			return r.code
		}
	}
	return "rejected"
}

// PublicFailureCode is what the API says about a job that failed or is uncertain, from a closed set: a stored code can be
// a vendor's own string, which never reaches the browser. It is empty for any other status.
func PublicFailureCode(status, stored, step, providerName string) string {
	switch status {
	case "needs_reconciliation":
		// Only HeyGen (and the Fake) can look work up by idempotency key, and the one-call voice steps are never looked up.
		if (providerName == "heygen" || providerName == "fake") && !strings.HasPrefix(step, "voice") {
			return "checking"
		}
		return "needs_operator"
	case "failed", "cancelled":
	default:
		return ""
	}
	switch stored {
	case "content_refused", "rate_limited", "configuration", "cost_ceiling", "rejected", "audio_failed", "assignment_revoked":
		return stored
	}
	if refusedContent(stored) {
		return "content_refused"
	}
	if s := strings.ToLower(stored); strings.Contains(s, "quota") || strings.Contains(s, "insufficient_credit") {
		return "configuration"
	}
	return "failed"
}

// refusedContent reports whether a vendor's answer or failure code blames the content itself.
func refusedContent(s string) bool {
	s = strings.ToLower(s)
	for _, mark := range []string{"moderation", "content_policy", "content policy", "content filtering", "safety system"} {
		if strings.Contains(s, mark) {
			return true
		}
	}
	return false
}
