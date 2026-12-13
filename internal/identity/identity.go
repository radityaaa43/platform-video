// Package identity owns users, Invitations, password hashing and server-side sessions (ADR 0008).
package identity

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/db"
)

// Lifetimes from ADR 0008 and the M2 step 1 spec.
const (
	InvitationTTL = 48 * time.Hour
	SessionIdle   = 12 * time.Hour
	SessionMaxAge = 7 * 24 * time.Hour
)

const minPassword, maxPassword = 12, 128

var (
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvitationNotFound = errors.New("invitation not found")
	ErrInvitationUsed     = errors.New("invitation already accepted")
	ErrInvitationRevoked  = errors.New("invitation revoked")
	ErrInvitationExpired  = errors.New("invitation expired")
	ErrEmailTaken         = errors.New("an account with this email already exists")
	ErrBadCredentials     = errors.New("email or password is wrong")
	ErrNoSession          = errors.New("no live session")
	ErrAdminExists        = errors.New("an Agency Admin already exists; invite further admins from the app")
)

// Service is the identity application service used by the HTTP API and the CLI.
type Service struct {
	Pool      *pgxpool.Pool
	PublicURL string           // origin the browser uses; Invitation links start with it
	Now       func() time.Time // injectable clock for expiry rules
}

// User is the signed-in person as the API exposes it.
type User struct {
	ID         int64
	Email      string
	AgencyRole string // "", "agency_admin" or "account_manager"
}

// Session is a live server-side session. Token is the raw cookie value and is never stored.
type Session struct {
	Token     string
	CSRFToken string
	User      User
}

// Invitation is what a holder of the token may see before accepting it.
type Invitation struct {
	Email      string
	AgencyRole string
}

func (s *Service) now() time.Time { return s.Now().UTC() }

// IssueAdminInvitation creates the bootstrap Agency Admin Invitation and returns its one-time link.
// It revokes any earlier bootstrap link that is still pending.
// The token travels in the URL fragment, so it never reaches server or proxy access logs.
func (s *Service) IssueAdminInvitation(ctx context.Context, email string) (string, error) {
	email = normalizeEmail(email)
	if !validEmail(email) {
		return "", ErrInvalidInput
	}
	raw, hash := newSecret()
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// Bootstrap only creates the first Agency Admin; later admins are invited by an admin.
		if exists, err := q.AgencyAdminExists(ctx); err != nil || exists {
			return cmp.Or(err, ErrAdminExists)
		}
		if err := q.RevokePendingBootstrapInvitations(ctx, ts(s.now())); err != nil {
			return err
		}
		id, err := q.CreateInvitation(ctx, db.CreateInvitationParams{
			Email:      email,
			AgencyRole: text("agency_admin"),
			TokenHash:  hash,
			ExpiresAt:  ts(s.now().Add(InvitationTTL)),
		})
		if err != nil {
			return err
		}
		return audit(ctx, q, 0, "invitation.issued", "invitation", id, map[string]string{"agencyRole": "agency_admin"})
	})
	if err != nil {
		return "", err
	}
	return strings.TrimRight(s.PublicURL, "/") + "/invitation#" + raw, nil
}

// LookupInvitation returns a pending Invitation, or why it cannot be accepted.
func (s *Service) LookupInvitation(ctx context.Context, token string) (Invitation, error) {
	inv, err := db.New(s.Pool).GetInvitationByTokenHash(ctx, digest(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, ErrInvitationNotFound
	}
	if err != nil {
		return Invitation{}, err
	}
	if err := s.pending(inv); err != nil {
		return Invitation{}, err
	}
	return Invitation{Email: inv.Email, AgencyRole: inv.AgencyRole.String}, nil
}

func (s *Service) pending(inv db.Invitation) error {
	switch {
	case inv.AcceptedAt.Valid:
		return ErrInvitationUsed
	case inv.RevokedAt.Valid:
		return ErrInvitationRevoked
	case !s.now().Before(inv.ExpiresAt.Time):
		return ErrInvitationExpired
	}
	return nil
}

// AcceptInvitation creates the invited account and marks the Invitation used, in one transaction.
func (s *Service) AcceptInvitation(ctx context.Context, token, password string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || n > maxPassword {
		return ErrInvalidInput
	}
	hash := hashPassword(password) // slow; kept outside the transaction
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		inv, err := q.LockInvitationByTokenHash(ctx, digest(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvitationNotFound
		}
		if err != nil {
			return err
		}
		if err := s.pending(inv); err != nil {
			return err
		}
		// shortcut: a second Invitation for an existing account is refused here; ticket #5 attaches it instead.
		userID, err := q.CreateUser(ctx, db.CreateUserParams{Email: inv.Email, PasswordHash: hash, AgencyRole: inv.AgencyRole})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEmailTaken
		}
		if err != nil {
			return err
		}
		if n, err := q.MarkInvitationAccepted(ctx, db.MarkInvitationAcceptedParams{ID: inv.ID, AcceptedAt: ts(s.now())}); err != nil || n != 1 {
			return cmp.Or(err, ErrInvitationUsed)
		}
		return audit(ctx, q, userID, "invitation.accepted", "invitation", inv.ID, nil)
	})
}

// SignIn checks the password and starts a new session, ending the session the browser held before (rotation).
// addr is the client address. A throttled attempt returns *ThrottledError without checking the password.
func (s *Service) SignIn(ctx context.Context, email, password, previousToken, addr string) (Session, error) {
	email = normalizeEmail(email)
	account := digest("account:" + email) // unknown emails are throttled too, so throttling reveals nothing
	attempt, err := s.admit(ctx, account, digest("address:"+addr))
	if err != nil {
		return Session{}, err
	}
	q := db.New(s.Pool)
	u, err := q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		verifyPassword(dummyHash, password)
		return Session{}, ErrBadCredentials
	}
	if err != nil {
		return Session{}, err
	}
	if !verifyPassword(u.PasswordHash, password) || u.DisabledAt.Valid {
		return Session{}, ErrBadCredentials
	}
	raw, hash := newSecret()
	csrf, _ := newSecret()
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if previousToken != "" {
			if _, err := q.DeleteSession(ctx, digest(previousToken)); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if err := q.CreateSession(ctx, db.CreateSessionParams{TokenHash: hash, UserID: u.ID, CsrfToken: csrf, CreatedAt: ts(s.now())}); err != nil {
			return err
		}
		if err := q.ForgetSignInAttempts(ctx, db.ForgetSignInAttemptsParams{Subject: account, ID: attempt}); err != nil {
			return err
		}
		return audit(ctx, q, u.ID, "auth.sign_in", "user", u.ID, nil)
	})
	if err != nil {
		return Session{}, err
	}
	return Session{Token: raw, CSRFToken: csrf, User: User{ID: u.ID, Email: u.Email, AgencyRole: u.AgencyRole.String}}, nil
}

// Authenticate returns the live session for a cookie value and records the activity.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrNoSession
	}
	now := s.now()
	row, err := db.New(s.Pool).TouchSession(ctx, db.TouchSessionParams{
		Now:            ts(now),
		TokenHash:      digest(token),
		IdleCutoff:     ts(now.Add(-SessionIdle)),
		AbsoluteCutoff: ts(now.Add(-SessionMaxAge)),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, err
	}
	return Session{Token: token, CSRFToken: row.CsrfToken, User: User{ID: row.ID, Email: row.Email, AgencyRole: row.AgencyRole.String}}, nil
}

// SignOut deletes the session, so a copied cookie stops working.
func (s *Service) SignOut(ctx context.Context, token string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		userID, err := q.DeleteSession(ctx, digest(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSession
		}
		if err != nil {
			return err
		}
		return audit(ctx, q, userID, "auth.sign_out", "user", userID, nil)
	})
}

// audit appends an event. Callers pass metadata without secrets: never tokens, passwords or session IDs.
func audit(ctx context.Context, q *db.Queries, actor int64, action, subjectType string, subjectID int64, metadata map[string]string) error {
	if metadata == nil {
		metadata = map[string]string{}
	}
	meta, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return q.InsertAuditEvent(ctx, db.InsertAuditEventParams{
		ActorUserID: pgtype.Int8{Int64: actor, Valid: actor != 0},
		Action:      action,
		SubjectType: subjectType,
		SubjectID:   pgtype.Int8{Int64: subjectID, Valid: true},
		Metadata:    meta,
	})
}

// newSecret returns a 256-bit random token and the digest that is stored instead of it.
func newSecret() (raw string, hash []byte) {
	b := make([]byte, 32)
	rand.Read(b)
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, digest(raw)
}

func digest(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func validEmail(e string) bool {
	at := strings.IndexByte(e, '@')
	return at > 0 && at < len(e)-1 && len(e) <= 254 && !strings.ContainsAny(e, " \t\r\n")
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
