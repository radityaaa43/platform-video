package storage_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/storage"
)

func TestFilesystemSatisfiesTheStorageContract(t *testing.T) {
	fsys, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fsys.Close() })
	contract(t, fsys)
}

// testS3 opens the S3 Storage that the TEST_S3_* variables name (a MinIO bucket: CI runs one as a service container),
// and skips without them.
func testS3(t *testing.T) *storage.S3 {
	t.Helper()
	if os.Getenv("TEST_S3_ENDPOINT") == "" {
		t.Skip("TEST_S3_ENDPOINT is unset: no MinIO to test against (docker compose up -d minio, then see .env.example)")
	}
	s, err := storage.S3FromEnv(func(k string) string { return os.Getenv("TEST_" + k) })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestS3SatisfiesTheStorageContract(t *testing.T) {
	contract(t, testS3(t))
}

// A presigned URL reads one object without credentials until it expires, at most 15 minutes out; the bucket itself
// refuses anonymous reads.
func TestS3PresignsShortLivedReadURLsOnAPrivateBucket(t *testing.T) {
	s := testS3(t)
	ctx := t.Context()
	if _, err := s.Put(ctx, "presign/object", strings.NewReader("keyframe")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Delete(context.WithoutCancel(ctx), "presign/object") })

	raw, err := s.Presign(ctx, "presign/object", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got, status := get(t, raw); status != http.StatusOK || got != "keyframe" {
		t.Fatalf("presigned GET: %d %q", status, got)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if exp := u.Query().Get("X-Amz-Expires"); exp != "900" {
		t.Errorf("X-Amz-Expires=%s, want 900", exp)
	}
	u.RawQuery = ""
	if _, status := get(t, u.String()); status != http.StatusForbidden {
		t.Errorf("anonymous GET of the object: %d, want 403", status)
	}

	for _, ttl := range []time.Duration{0, -time.Second, 15*time.Minute + time.Second} {
		if _, err := s.Presign(ctx, "presign/object", ttl); err == nil {
			t.Errorf("presign accepted ttl %s", ttl)
		}
	}
	if _, err := s.Presign(ctx, "../escape", time.Minute); err == nil {
		t.Error("presign accepted key ../escape")
	}
}

func get(t *testing.T, u string) (string, int) {
	t.Helper()
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b), res.StatusCode
}

// contract is what any Storage implementation (the filesystem, S3 for MinIO and R2) must satisfy.
func contract(t *testing.T, s storage.Storage) {
	t.Helper()
	ctx := t.Context()
	read := func(key string, offset, length int64) string {
		t.Helper()
		r, err := s.Open(ctx, key, offset, length)
		if err != nil {
			t.Fatalf("open %s: %v", key, err)
		}
		defer r.Close()
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	if n, err := s.Put(ctx, "a/b/object", strings.NewReader("0123456789")); err != nil || n != 10 {
		t.Fatalf("put: %d, %v", n, err)
	}
	if got := read("a/b/object", 0, -1); got != "0123456789" {
		t.Fatalf("whole object %q", got)
	}
	if got := read("a/b/object", 3, 4); got != "3456" {
		t.Fatalf("ranged read %q, want 3456", got)
	}
	if got := read("a/b/object", 8, 100); got != "89" {
		t.Fatalf("range past the end %q, want 89", got)
	}
	if got := read("a/b/object", 4, -1); got != "456789" {
		t.Fatalf("read from an offset to the end %q, want 456789", got)
	}
	if got := read("a/b/object", 0, 0); got != "" {
		t.Fatalf("zero-length read %q", got)
	}
	if got := read("a/b/object", 10, -1) + read("a/b/object", 20, 5); got != "" {
		t.Fatalf("read at or past the end %q, want nothing", got)
	}
	if _, err := s.Put(ctx, "a/b/object", strings.NewReader("new")); err != nil || read("a/b/object", 0, -1) != "new" {
		t.Fatalf("put over an existing key must replace it: %v", err)
	}

	if err := s.Delete(ctx, "a/b/object"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, "a/b/object", 0, -1); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("open after delete: %v, want ErrNotFound", err)
	}
	if _, err := s.Open(ctx, "a/b/object", 3, 4); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("ranged open after delete: %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, "a/b/object"); err != nil {
		t.Fatalf("deleting a missing object: %v", err)
	}

	for _, key := range []string{"", "../escape", "/abs", "a/../../escape", "a//b", "a/./b"} {
		if _, err := s.Put(ctx, key, strings.NewReader("x")); err == nil {
			t.Errorf("put accepted key %q", key)
		}
		if _, err := s.Open(ctx, key, 0, -1); err == nil || errors.Is(err, storage.ErrNotFound) {
			t.Errorf("open accepted key %q: %v", key, err)
		}
		if err := s.Delete(ctx, key); err == nil {
			t.Errorf("delete accepted key %q", key)
		}
	}
	failing := io.MultiReader(strings.NewReader("partial"), errReader{})
	if _, err := s.Put(ctx, "broken", failing); err == nil {
		t.Fatal("a failing reader must fail the put")
	}
	if _, err := s.Open(ctx, "broken", 0, -1); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("a failed put left an object behind: %v", err)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }
