package main

import "testing"

// The fake Insights adapter is for development and test only: any other environment has none and the publisher refuses to start.
func TestFakeInsightsIsAllowedOnlyInDevelopmentAndTest(t *testing.T) {
	for env, ok := range map[string]bool{"development": true, "test": true, "production": false, "staging": false, "": false} {
		ins, err := insights(env)
		if (err == nil) != ok || (err == nil) != (ins != nil) {
			t.Errorf("APP_ENV=%q: err=%v", env, err)
		}
	}
}
