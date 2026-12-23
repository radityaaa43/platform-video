package publication

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// maxTogether is how many packages of a video one request may name.
const maxTogether = 50

// errAlreadyRecorded: what the request asks of the version it names is on record already, so a repeated request is harmless.
var errAlreadyRecorded = errors.New("already recorded")

// Seen names a package and the version the person read. A submission also carries what the draft said, because a draft changes
// in place without a new version number.
type Seen struct {
	PackageID int64
	Version   int32
	EditInput
}

// Result is what happened to one package of a request about a whole video. Outcome is "recorded", "already_recorded" (the same
// thing was on record before) or "refused", with the code of the Refusal. Package is how it stands now.
type Result struct {
	Outcome string
	Code    string
	Package Package
}

// SubmitVideo submits the named draft packages of one Video Version, each by the rules of Submit.
func (s *Service) SubmitVideo(ctx context.Context, actor access.Actor, brandID, videoVersionID int64, packages []Seen) ([]Result, error) {
	return s.together(ctx, actor, brandID, videoVersionID, packages, access.ManagePackages, func(tx pgx.Tx, q *db.Queries, p Seen) error {
		return s.submit(ctx, tx, q, actor.UserID, brandID, p.PackageID, 0, &p)
	})
}

// DecideVideo records one decision on the named packages of one Video Version, each by the rules of Decide: every package gets
// its own Approval under the mandate version it was submitted under.
func (s *Service) DecideVideo(ctx context.Context, actor access.Actor, brandID, videoVersionID int64, packages []Seen, decision, comment string) ([]Result, error) {
	return s.together(ctx, actor, brandID, videoVersionID, packages, access.DecidePackages, func(tx pgx.Tx, q *db.Queries, p Seen) error {
		return s.decide(ctx, tx, q, actor, brandID, p, decision, comment)
	})
}

// together runs each on every named package in one transaction, locked in id order after the Brand. A Refusal concerns its own
// package and undoes nothing of the others; any other error undoes the whole request.
func (s *Service) together(ctx context.Context, actor access.Actor, brandID, videoVersionID int64, packages []Seen, action access.BrandAction, each func(pgx.Tx, *db.Queries, Seen) error) ([]Result, error) {
	packages = slices.SortedFunc(slices.Values(packages), func(a, b Seen) int { return cmp.Compare(a.PackageID, b.PackageID) })
	ids := make([]int64, len(packages))
	for i, p := range packages {
		ids[i] = p.PackageID
	}
	out := make([]Result, len(packages))
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, action); err != nil {
			return err
		}
		unread := func(p Seen) bool { return p.Version < 1 } // decide takes version 0 as "whatever is newest"
		if len(ids) == 0 || len(ids) > maxTogether || len(slices.Compact(slices.Clone(ids))) != len(ids) || slices.ContainsFunc(packages, unread) {
			return ErrInvalidInput
		}
		if _, err := q.LockBrandForMandate(ctx, brandID); err != nil { // before the package locks, as in submit and decide
			return err
		}
		if locked, err := q.LockVideoPackages(ctx, db.LockVideoPackagesParams{BrandID: brandID, VideoVersionID: videoVersionID, Ids: ids}); err != nil {
			return err
		} else if len(locked) != len(ids) {
			return access.ErrNotVisible
		}
		for i, p := range packages {
			out[i].Outcome = "recorded"
			var refusal *Refusal
			err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error { return each(tx, db.New(tx), p) }) // a savepoint
			switch {
			case errors.Is(err, errAlreadyRecorded):
				out[i].Outcome = "already_recorded"
			case errors.As(err, &refusal):
				out[i].Outcome, out[i].Code = "refused", refusal.Code
			case err != nil:
				return err
			}
			if out[i].Package, err = one(ctx, q, actor, brandID, p.PackageID); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}
