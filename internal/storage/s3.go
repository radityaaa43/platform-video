package storage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// MaxPresignTTL is the longest a presigned URL lives (Workflow V2: vendor inputs expire within 15 minutes).
const MaxPresignTTL = 15 * time.Minute

// S3 is the Storage on one private bucket of an S3-compatible store: MinIO in development, Cloudflare R2 later.
type S3 struct {
	client *minio.Client
	bucket string
}

// S3FromEnv opens the S3 Storage that S3_ENDPOINT (an http:// or https:// URL), S3_BUCKET, S3_ACCESS_KEY_ID and
// S3_SECRET_ACCESS_KEY name; S3_REGION (default us-east-1, "auto" on R2) and S3_PATH_STYLE (true or false; unset lets
// the client choose) are optional. With none of them set it returns nil and no error: the caller keeps the filesystem.
// Some but not all required ones set is an error naming the missing ones, never a silent fallback.
func S3FromEnv(getenv func(string) string) (*S3, error) {
	required := []string{"S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY"}
	var set bool
	var missing []string
	for _, k := range append(required, "S3_REGION", "S3_PATH_STYLE") {
		set = set || getenv(k) != ""
	}
	if !set {
		return nil, nil
	}
	for _, k := range required {
		if getenv(k) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("S3 Storage needs %s; set it, or unset every S3_ variable to use the filesystem Storage", strings.Join(missing, " and "))
	}
	endpoint, err := url.Parse(getenv("S3_ENDPOINT"))
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" || strings.Trim(endpoint.Path, "/") != "" {
		return nil, errors.New("S3_ENDPOINT must be an http:// or https:// URL without a path")
	}
	lookup := minio.BucketLookupAuto
	if v := getenv("S3_PATH_STYLE"); v != "" {
		pathStyle, err := strconv.ParseBool(v)
		if err != nil {
			return nil, errors.New("S3_PATH_STYLE must be true or false")
		}
		lookup = minio.BucketLookupDNS
		if pathStyle {
			lookup = minio.BucketLookupPath
		}
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(getenv("S3_ACCESS_KEY_ID"), getenv("S3_SECRET_ACCESS_KEY"), ""),
		Secure: endpoint.Scheme == "https",
		// A set region also keeps presigning offline: the client never asks the store for the bucket's location.
		Region:       cmp.Or(getenv("S3_REGION"), "us-east-1"),
		BucketLookup: lookup,
	})
	if err != nil {
		return nil, fmt.Errorf("S3 Storage: %w", err)
	}
	return &S3{client: client, bucket: getenv("S3_BUCKET")}, nil
}

func (s *S3) Put(ctx context.Context, key string, r io.Reader) (int64, error) {
	if err := checkKey(key); err != nil {
		return 0, err
	}
	// An unknown size uploads in parts of PartSize, so memory stays bounded; S3 publishes an object only when the
	// upload completes, so a failed Put leaves nothing under key.
	info, err := s.client.PutObject(ctx, s.bucket, key, r, -1, minio.PutObjectOptions{PartSize: 16 << 20})
	if err != nil {
		return 0, err
	}
	return info.Size, nil
}

func (s *S3) Open(ctx context.Context, key string, offset, length int64) (io.ReadCloser, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}
	if offset < 0 {
		return nil, fmt.Errorf("storage: negative offset %d", offset)
	}
	var opts minio.GetObjectOptions
	switch {
	case length > 0:
		_ = opts.SetRange(offset, offset+length-1)
	case offset > 0:
		_ = opts.SetRange(offset, 0)
	}
	obj, err := s.client.GetObject(ctx, s.bucket, key, opts)
	if err != nil {
		return nil, err
	}
	if _, err := obj.Stat(); err != nil { // the first request: GetObject alone sends nothing
		obj.Close()
		switch minio.ToErrorResponse(err).Code {
		case minio.NoSuchKey:
			return nil, ErrNotFound
		case "InvalidRange": // an offset at or past the end reads nothing, as on the filesystem
			return io.NopCloser(strings.NewReader("")), nil
		}
		return nil, err
	}
	if length == 0 {
		return limited{io.LimitReader(obj, 0), obj}, nil
	}
	return obj, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

// Presign returns a URL that reads the object without credentials until ttl passes, at most MaxPresignTTL. It is a
// bearer credential: never log or store it.
func (s *S3) Presign(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if err := checkKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 || ttl > MaxPresignTTL {
		return "", fmt.Errorf("storage: presign ttl %s is outside (0, %s]", ttl, MaxPresignTTL)
	}
	u, err := s.client.PresignedGetObject(ctx, s.bucket, key, ttl, nil)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
