package catalog

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/purge"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// ReferenceFile is one immutable version in a SKU's Product Reference Pack.
type ReferenceFile = db.GetReferenceFileRow

const maxFilename = 200

// skuInBrand answers whether the SKU exists in the Brand; another Brand's SKU is as missing as an unknown one.
func skuInBrand(ctx context.Context, q *db.Queries, brandID, skuID int64) error {
	if _, err := q.GetSKU(ctx, db.GetSKUParams{ID: skuID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	return nil
}

// ListReferences returns the SKU's reference files, newest version first, and whether the actor may import more.
func (s *Service) ListReferences(ctx context.Context, actor access.Actor, brandID, skuID int64) (canManage bool, refs []ReferenceFile, err error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadCatalog)
	if err != nil {
		return false, nil, err
	}
	if err := skuInBrand(ctx, q, brandID, skuID); err != nil {
		return false, nil, err
	}
	rows, err := q.ListSKUReferenceFiles(ctx, db.ListSKUReferenceFilesParams{SkuID: skuID, BrandID: brandID})
	if err != nil {
		return false, nil, err
	}
	staff := access.AuthorizeBrand(brand.HeldRoles, access.ReadProductionNotes) == nil // who did what is for Agency staff
	refs = make([]ReferenceFile, len(rows))
	for i, r := range rows {
		refs[i] = ReferenceFile(r)
		if !staff {
			refs[i].ImportedBy = ""
		}
	}
	return access.AuthorizeBrand(brand.HeldRoles, access.ManageCatalog) == nil, refs, nil
}

// ImportReference stores file as the SKU's next reference version, after stageUpload has checked it.
func (s *Service) ImportReference(ctx context.Context, actor access.Actor, brandID, skuID int64, filename string, file io.Reader) (ReferenceFile, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ManageCatalog); err != nil {
		return ReferenceFile{}, err // before a byte is read: an unauthorized upload is never stored
	}
	if err := skuInBrand(ctx, q, brandID, skuID); err != nil {
		return ReferenceFile{}, err
	}

	up, err := s.stageUpload(ctx, brandID, "references", file, "image", "video")
	if err != nil {
		return ReferenceFile{}, err
	}
	m, n, checksum, objectKey := up.media, up.size, up.sha256, up.objectKey

	var out ReferenceFile
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// The assignment may have been revoked while the file uploaded.
		if _, err := authorize(ctx, q, actor, brandID, access.ManageCatalog); err != nil {
			return err
		}
		if _, err := q.LockSKU(ctx, db.LockSKUParams{ID: skuID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		ins, err := q.InsertReferenceFile(ctx, db.InsertReferenceFileParams{
			BrandID: brandID, SkuID: skuID, Kind: m.kind, ObjectKey: objectKey, OriginalFilename: cleanFilename(filename),
			ContentType: m.contentType, SizeBytes: n, Sha256: checksum, Width: m.width, Height: m.height, DurationMs: m.durationMs, ImportedBy: actor.UserID,
		})
		if err != nil {
			return err
		}
		if out, err = getReference(ctx, q, brandID, skuID, ins.Version); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "reference.imported", Brand: brandID, SubjectType: "reference_file", SubjectID: ins.ID,
			Metadata: map[string]string{"sku_id": strconv.FormatInt(skuID, 10), "version": strconv.Itoa(int(ins.Version)), "filename": out.OriginalFilename}})
	})
	return out, err
}

// Clip is a video that passed inspection and sits at its object key.
type Clip struct {
	Key, SHA256   string
	Poster        string // the object key of its poster, "" when none could be made
	DurationMs    int64
	SizeBytes     int64
	Width, Height int32
}

// StageClip checks an uploaded video like every upload and stores it for the Brand under area ("takes" for a Take,
// "video-versions" for an External Finish). The caller has already authorized the upload.
func (s *Service) StageClip(ctx context.Context, brandID int64, area string, file io.Reader) (Clip, error) {
	up, err := s.stageUpload(ctx, brandID, area, file, "video")
	if err != nil {
		return Clip{}, err
	}
	clip := Clip{Key: up.objectKey, SHA256: up.sha256, DurationMs: int64(up.durationMs.Int32), SizeBytes: up.size, Width: up.width, Height: up.height}
	if r, err := s.Storage.Open(ctx, up.objectKey, 0, -1); err == nil {
		defer r.Close()
		clip.Poster = StorePoster(ctx, s.Storage, brandID, up.sha256, r)
	}
	return clip, nil
}

// stagedUpload is an upload that passed inspection and sits at its final object key.
type stagedUpload struct {
	media
	size      int64
	sha256    string
	objectKey string
}

// stageUpload stores file under a unique quarantine key until inspect passes, then moves it to its
// content-addressed key under brands/<id>/<area> (agency/<area> when brandID is 0, an Agency-owned asset); the
// quarantine copy is deleted whatever the outcome, so a rejected or failed upload never stays behind. Only the
// media kinds listed in kinds are accepted.
func (s *Service) stageUpload(ctx context.Context, brandID int64, area string, file io.Reader, kinds ...string) (stagedUpload, error) {
	var id [16]byte
	_, _ = rand.Read(id[:])
	quarantine := "quarantine/" + hex.EncodeToString(id[:])
	defer func() { _ = s.Storage.Delete(context.WithoutCancel(ctx), quarantine) }()

	digest := sha256.New()
	n, err := s.Storage.Put(ctx, quarantine, io.TeeReader(io.LimitReader(file, MaxFileSize+1), digest))
	if err != nil {
		return stagedUpload{}, err
	}
	if n > MaxFileSize {
		return stagedUpload{}, FileTooLarge
	}
	m, err := s.inspect(ctx, quarantine)
	if err != nil {
		return stagedUpload{}, err
	}
	if !slices.Contains(kinds, m.kind) {
		return stagedUpload{}, UnsupportedType
	}
	checksum := hex.EncodeToString(digest.Sum(nil))
	// Content-addressed within the Brand: identical bytes share one object, so Purge must count the versions that
	// use an object_key before deleting it.
	objectKey := fmt.Sprintf("brands/%d/%s/%s", brandID, area, checksum)
	if brandID == 0 {
		objectKey = fmt.Sprintf("agency/%s/%s", area, checksum)
	}
	// Promoted before the caller's transaction, so the copy does not hold its lock. shortcut: if the transaction then
	// fails, the object stays as an unreferenced orphan; sweeping those belongs with Purge.
	if err := s.promote(ctx, quarantine, objectKey); err != nil {
		return stagedUpload{}, err
	}
	return stagedUpload{media: m, size: n, sha256: checksum, objectKey: objectKey}, nil
}

func (s *Service) promote(ctx context.Context, from, to string) error {
	r, err := s.Storage.Open(ctx, from, 0, -1)
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = s.Storage.Put(ctx, to, r)
	return err
}

func getReference(ctx context.Context, q *db.Queries, brandID, skuID int64, version int32) (ReferenceFile, error) {
	ref, err := q.GetReferenceFile(ctx, db.GetReferenceFileParams{SkuID: skuID, BrandID: brandID, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return ref, access.ErrNotVisible
	}
	return ref, err
}

// OpenReference runs the policy and opens the file for streaming; the caller closes it. A download is audited
// before any byte is sent. The policy runs on every call, so a revoked assignment fails the next request.
func (s *Service) OpenReference(ctx context.Context, actor access.Actor, brandID, skuID int64, version int32, download bool) (ReferenceFile, io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ReadCatalog); err != nil {
		return ReferenceFile{}, nil, err
	}
	ref, err := getReference(ctx, q, brandID, skuID, version)
	if err != nil {
		return ref, nil, err
	}
	if ref.PurgeState != "available" {
		return ref, nil, purge.ErrPurged
	}
	if download {
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "reference.downloaded", Brand: brandID, SubjectType: "reference_file", SubjectID: ref.ID,
			Metadata: map[string]string{"sku_id": strconv.FormatInt(skuID, 10), "version": strconv.Itoa(int(ref.Version))}}); err != nil {
			return ref, nil, err
		}
	}
	return ref, &objectReader{ctx: ctx, store: s.Storage, key: ref.ObjectKey, size: ref.SizeBytes}, nil
}

// objectReader lets net/http serve a stored object, Range requests included: Seek only moves a position, and
// the next Read opens the object at that position through Storage's ranged open.
type objectReader struct {
	ctx   context.Context
	store storage.Storage
	key   string
	size  int64
	pos   int64
	rc    io.ReadCloser
}

func (o *objectReader) Read(p []byte) (int, error) {
	if o.pos >= o.size {
		return 0, io.EOF
	}
	if o.rc == nil {
		rc, err := o.store.Open(o.ctx, o.key, o.pos, o.size-o.pos)
		if err != nil {
			return 0, err
		}
		o.rc = rc
	}
	n, err := o.rc.Read(p)
	o.pos += int64(n)
	return n, err
}

func (o *objectReader) Seek(offset int64, whence int) (int64, error) {
	var pos int64
	switch whence {
	case io.SeekStart:
		pos = offset
	case io.SeekCurrent:
		pos = o.pos + offset
	case io.SeekEnd:
		pos = o.size + offset
	default:
		return 0, errors.New("objectReader: invalid whence")
	}
	if pos < 0 {
		return 0, errors.New("objectReader: negative position")
	}
	if pos != o.pos && o.rc != nil {
		o.rc.Close()
		o.rc = nil
	}
	o.pos = pos
	return pos, nil
}

func (o *objectReader) Close() error {
	if o.rc == nil {
		return nil
	}
	return o.rc.Close()
}

// cleanFilename keeps the last path element of the name the browser sent, without control characters.
func cleanFilename(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = name[strings.LastIndex(name, "/")+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > maxFilename {
		name = string([]rune(name)[:maxFilename])
	}
	if name == "" {
		return "reference"
	}
	return name
}

// NewObjectReader lets net/http serve a stored object the same way the Catalog does: Range requests included.
func NewObjectReader(ctx context.Context, store storage.Storage, key string, size int64) io.ReadSeekCloser {
	return &objectReader{ctx: ctx, store: store, key: key, size: size}
}
