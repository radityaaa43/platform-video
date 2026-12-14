package storage_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/storage"
)

// The contract any Storage implementation (filesystem now, R2 before the pilot) must satisfy.
func TestFilesystemSatisfiesTheStorageContract(t *testing.T) {
	fsys, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fsys.Close() })
	var s storage.Storage = fsys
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
	if _, err := s.Put(ctx, "a/b/object", strings.NewReader("new")); err != nil || read("a/b/object", 0, -1) != "new" {
		t.Fatalf("put over an existing key must replace it: %v", err)
	}

	if err := s.Delete(ctx, "a/b/object"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, "a/b/object", 0, -1); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("open after delete: %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, "a/b/object"); err != nil {
		t.Fatalf("deleting a missing object: %v", err)
	}

	for _, key := range []string{"", "../escape", "/abs", "a/../../escape", "a//b", "a/./b"} {
		if _, err := s.Put(ctx, key, strings.NewReader("x")); err == nil {
			t.Errorf("put accepted key %q", key)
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
