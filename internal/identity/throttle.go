package identity

import (
	"context"
	"encoding/binary"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/db"
)

// Sign-in throttling (ADR 0008, M2 step 1): every attempt counts against the account and the client
// address until it succeeds. A key at its limit is refused for the rest of its window, so the
// lockout ends by itself and a flood of attempts cannot extend it.
const (
	SignInThrottleWindow = 15 * time.Minute
	maxAccountAttempts   = 5
	maxAddressAttempts   = 20
)

// ThrottledError is returned when a sign-in is refused before the password is checked.
type ThrottledError struct{ RetryAfter time.Duration }

func (e *ThrottledError) Error() string { return "too many sign-in attempts" }

// admit records one attempt against the account and the address, or refuses it with *ThrottledError.
// It returns the id of the address attempt, which a successful sign-in forgets.
func (s *Service) admit(ctx context.Context, account, address []byte) (addressAttempt int64, err error) {
	keys := []struct {
		subject []byte
		limit   int32
	}{{account, maxAccountAttempts}, {address, maxAddressAttempts}}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		now := s.now()
		since := ts(now.Add(-SignInThrottleWindow))
		// Locks are taken in one fixed order (account, then address) so concurrent sign-ins cannot deadlock.
		for _, k := range keys {
			if err := q.LockSignInSubject(ctx, int64(binary.BigEndian.Uint64(k.subject))); err != nil {
				return err
			}
		}
		if err := q.PruneSignInAttempts(ctx, since); err != nil {
			return err
		}
		var retryAfter time.Duration
		for _, k := range keys {
			at, err := q.LimitingSignInAttempt(ctx, db.LimitingSignInAttemptParams{Subject: k.subject, Since: since, Skip: k.limit - 1})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			retryAfter = max(retryAfter, at.Time.Add(SignInThrottleWindow).Sub(now))
		}
		if retryAfter > 0 {
			return &ThrottledError{RetryAfter: retryAfter}
		}
		if _, err := q.RecordSignInAttempt(ctx, db.RecordSignInAttemptParams{Subject: account, AttemptedAt: ts(now)}); err != nil {
			return err
		}
		addressAttempt, err = q.RecordSignInAttempt(ctx, db.RecordSignInAttemptParams{Subject: address, AttemptedAt: ts(now)})
		return err
	})
	return addressAttempt, err
}
