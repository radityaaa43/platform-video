package identity

import (
	"strings"
	"testing"
)

// The cheap test hash is opt-in per test binary, so production parameters must be what this binary hashes with.
func TestPasswordHashUsesProductionParametersByDefault(t *testing.T) {
	h := hashPassword("correct horse battery")
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("hash parameters changed: %.40s", h)
	}
	if !verifyPassword(h, "correct horse battery") || verifyPassword(h, "wrong") {
		t.Fatal("verifyPassword does not accept exactly the hashed password")
	}
}

func TestCheapPasswordHashStillVerifiesAndKeepsOldHashesValid(t *testing.T) {
	old := hashPassword("pw")
	saved := hashParams
	t.Cleanup(func() { hashParams = saved })
	UseCheapPasswordHashInTests()
	cheap := hashPassword("pw")
	if !strings.Contains(cheap, "$m=8,t=1,p=1$") {
		t.Fatalf("cheap hash not applied: %.40s", cheap)
	}
	if !verifyPassword(cheap, "pw") || verifyPassword(cheap, "other") {
		t.Fatal("cheap hash does not verify")
	}
	if !verifyPassword(old, "pw") {
		t.Fatal("a production-cost hash stopped verifying")
	}
}
