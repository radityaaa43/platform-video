package main

import (
	"strings"
	"testing"
)

// The fal.ai verification run is paid only with --live and a --max-cost of at most 5 USD, and an estimate above that cap
// stops it before anything is sent.
func TestActionIsGuardedByLiveAndMaxCost(t *testing.T) {
	t.Setenv("FAL_KEY", "test")
	t.Setenv("FAL_USD_PER_SECOND", "0.08")
	args := []string{"--route", "image_to_video", "--image-url", "https://storage.test/still.png?sig=x", "--seconds", "5"}
	if err := run(t.Context(), "action", append(args, "--live")); err == nil || !strings.Contains(err.Error(), "--max-cost") {
		t.Errorf("--live without --max-cost: %v", err)
	}
	if err := run(t.Context(), "action", append(args, "--live", "--max-cost", "6")); err == nil || !strings.Contains(err.Error(), "--max-cost") {
		t.Errorf("--max-cost above 5: %v", err)
	}
	// 5 s is 81 frames, US$0.405 at US$0.08 per billed second.
	if err := run(t.Context(), "action", append(args, "--live", "--max-cost", "0.40")); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
		t.Errorf("estimate above --max-cost: %v", err)
	}
	t.Setenv("FAL_KEY", "")
	if err := run(t.Context(), "action", append(args, "--live", "--max-cost", "1")); err == nil || !strings.Contains(err.Error(), "FAL_KEY") {
		t.Errorf("--live without FAL_KEY: %v", err)
	}
}
