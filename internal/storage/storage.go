// Package storage is the one interface to private object storage (ADR 0008, ENGINEERING.md). The domain and
// the API depend only on Storage, so Cloudflare R2 can replace the filesystem without changing either.
package storage

import (
	"context"
	"errors"
	"io"
)

// ErrNotFound means no object has the key.
var ErrNotFound = errors.New("object not found")

// Storage keeps immutable byte objects under keys such as "brands/7/references/ab12...". Keys are
// slash-separated and server-generated; an implementation rejects any key that could leave its store.
type Storage interface {
	// Put stores r under key, replacing an object already there, and returns the bytes stored. A failed Put
	// leaves no object under key.
	Put(ctx context.Context, key string, r io.Reader) (int64, error)
	// Open reads length bytes of the object starting at offset; a negative length reads to the end.
	// A missing object is ErrNotFound.
	Open(ctx context.Context, key string, offset, length int64) (io.ReadCloser, error)
	// Delete removes the object. Deleting a missing object is not an error.
	Delete(ctx context.Context, key string) error
}
