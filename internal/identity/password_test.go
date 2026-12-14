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
	saved, savedDummy := hashParams, dummyHash
	t.Cleanup(func() { hashParams, dummyHash = saved, savedDummy })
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

// An unknown email is verified against dummyHash, so sign-in costs the same whether or not the email exists
// only while dummyHash carries the same Argon2id cost as a real hash, in production and in the cheap test mode.
func TestUnknownEmailsVerifyAHashOfTheSameCost(t *testing.T) {
	cost := func(h string) string { return strings.Split(h, "$")[3] }
	if cost(dummyHash) != cost(hashPassword("x")) {
		t.Fatalf("dummy hash cost %s, real hash cost %s", cost(dummyHash), cost(hashPassword("x")))
	}
	saved, savedDummy := hashParams, dummyHash
	t.Cleanup(func() { hashParams, dummyHash = saved, savedDummy })
	UseCheapPasswordHashInTests()
	if cost(dummyHash) != cost(hashPassword("x")) {
		t.Fatalf("cheap mode: dummy hash cost %s, real hash cost %s", cost(dummyHash), cost(hashPassword("x")))
	}
}
