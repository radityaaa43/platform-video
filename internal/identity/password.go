package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

const argonKeyLen = 32

// argonParams are the Argon2id parameters, encoded into every hash so they can be raised later without
// breaking old hashes. Only UseCheapPasswordHashInTests replaces them, and only inside a test binary.
type argonParams struct {
	time    uint32
	memory  uint32 // KiB
	threads uint8
}

var hashParams = argonParams{time: 3, memory: 64 * 1024, threads: 4}

// UseCheapPasswordHashInTests makes hashPassword fast so suites that sign in hundreds of times stay quick.
// Call it once from TestMain, before any test runs. It panics outside a test binary, so no production
// path can lower the cost. Verifying an existing hash uses the parameters encoded in it.
func UseCheapPasswordHashInTests() {
	if !testing.Testing() {
		panic("identity: UseCheapPasswordHashInTests called outside a test binary")
	}
	hashParams = argonParams{time: 1, memory: 8, threads: 1}
	dummyHash = hashPassword("unused-password-for-timing") // unknown emails verify as cheaply as known ones
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	p := hashParams
	key := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.time, p.threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	b64 := base64.RawStdEncoding
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash is verified against when the email is unknown, so timing does not reveal which emails exist.
var dummyHash = hashPassword("unused-password-for-timing")
