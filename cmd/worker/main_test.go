package main

import "testing"

// Fakes are for development and test only: any other environment has no Provider and the worker refuses to start, so
// the jobs a lock queued stay queued instead of being worked by a fake or by a live Provider nobody configured.
func TestFakeProvidersAreAllowedOnlyInDevelopmentAndTest(t *testing.T) {
	for env, ok := range map[string]bool{"development": true, "test": true, "production": false, "staging": false, "": false} {
		kf, act, voice, talking, err := providers(env)
		if (err == nil) != ok || (err == nil) != (kf != nil && act != nil && voice != nil && talking != nil) {
			t.Errorf("APP_ENV=%q: err=%v", env, err)
		}
	}
}
