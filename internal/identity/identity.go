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
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	auditlog "github.com/radityaaa43/platform-video/internal/audit" // the local audit helper below keeps the name audit
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
)

// Lifetimes from ADR 0008 and the M2 step 1 spec.
const (
	InvitationTTL = 48 * time.Hour
	SessionIdle   = 12 * time.Hour
	SessionMaxAge = 7 * 24 * time.Hour
)

const minPassword, maxPassword = 12, 128

var (
	ErrInvalidInput         = errors.New("invalid input")
	ErrInvitationNotFound   = errors.New("invitation not found")
	ErrInvitationUsed       = errors.New("invitation already accepted")
	ErrInvitationRevoked    = errors.New("invitation revoked")
	ErrInvitationExpired    = errors.New("invitation expired")
	ErrInvitationWrongEmail = errors.New("invitation is for another email")
	ErrAssignmentNotAllowed = errors.New("account is an Agency Admin and cannot be an Account Manager")
	ErrEmailTaken           = errors.New("an account with this email already exists")
	ErrBadCredentials       = errors.New("email or password is wrong")
	ErrNoSession            = errors.New("no live session")
	ErrAdminExists          = errors.New("an Agency Admin already exists; invite further admins from the app")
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
	Email         string
	AgencyRole    string
	BrandName     string // empty for the bootstrap Agency Admin Invitation
	Role          string // the Brand role it grants; empty for the bootstrap Invitation
	AccountExists bool   // the holder must sign in and claim it instead of choosing a password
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
			// no Brand and role: the bootstrap Invitation grants only the Agency-level role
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
	q := db.New(s.Pool)
	out := Invitation{Email: inv.Email, AgencyRole: inv.AgencyRole.String, Role: inv.Role.String}
	if inv.BrandID.Valid {
		if out.BrandName, err = q.GetBrandName(ctx, inv.BrandID.Int64); err != nil {
			return Invitation{}, err
		}
	}
	if _, err := q.GetUserByEmail(ctx, inv.Email); err == nil {
		out.AccountExists = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, err
	}
	return out, nil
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
		// An email that already has an account is refused here: its owner signs in and claims the Invitation.
		userID, err := q.CreateUser(ctx, db.CreateUserParams{Email: inv.Email, PasswordHash: hash, AgencyRole: inv.AgencyRole})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEmailTaken
		}
		if err != nil {
			return err
		}
		return s.accept(ctx, q, inv, userID)
	})
}

// ClaimInvitation accepts an Invitation for an existing account, which must be the one signed in with the
// Invitation's email. The Brand Assignment is added to that account.
func (s *Service) ClaimInvitation(ctx context.Context, user User, token string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		inv, err := q.LockInvitationByTokenHash(ctx, digest(token))
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !inv.BrandID.Valid { // the bootstrap link only creates an account
			return ErrInvitationNotFound
		}
		if err != nil {
			return err
		}
		if err := s.pending(inv); err != nil {
			return err
		}
		if normalizeEmail(user.Email) != inv.Email {
			return ErrInvitationWrongEmail
		}
		current, err := q.GetAgencyRole(ctx, user.ID)
		if err != nil {
			return err
		}
		if !access.CanHoldAssignment(current.String, inv.Role.String) {
			return ErrAssignmentNotAllowed
		}
		if inv.AgencyRole.Valid {
			if err := grantAgencyRole(ctx, q, user.ID, inv.BrandID.Int64, user.ID, inv.AgencyRole.String); err != nil {
				return err
			}
		}
		return s.accept(ctx, q, inv, user.ID)
	})
}

// accept grants the Invitation's Brand Assignment to userID, marks the Invitation used and audits both.
// It runs inside the caller's transaction, so a failure leaves no half-accepted Invitation.
func (s *Service) accept(ctx context.Context, q *db.Queries, inv db.Invitation, userID int64) error {
	if inv.BrandID.Valid {
		if _, err := q.GrantBrandAssignment(ctx, db.GrantBrandAssignmentParams{UserID: userID, BrandID: inv.BrandID.Int64, Role: inv.Role.String}); err != nil {
			return err
		}
		if err := auditlog.Record(ctx, q, auditlog.Event{Actor: userID, Action: "brand_assignment.granted", Brand: inv.BrandID.Int64, SubjectType: "brand", SubjectID: inv.BrandID.Int64,
			Metadata: map[string]string{"userId": strconv.FormatInt(userID, 10), "role": inv.Role.String}}); err != nil {
			return err
		}
		if inv.SelectInMandate {
			if err := selectAsInviter(ctx, q, inv, userID); err != nil {
				return err
			}
		}
	}
	if n, err := q.MarkInvitationAccepted(ctx, db.MarkInvitationAcceptedParams{ID: inv.ID, AcceptedAt: ts(s.now())}); err != nil || n != 1 {
		return cmp.Or(err, ErrInvitationUsed)
	}
	return auditlog.Record(ctx, q, auditlog.Event{Actor: userID, Action: "invitation.accepted", Brand: inv.BrandID.Int64, SubjectType: "invitation", SubjectID: inv.ID})
}

// selectAsInviter selects userID in the Brand Mandate on behalf of the inviter, who chose it when inviting. An inviter who was
// disabled or may no longer manage the mandate selects nobody: the person still gets the role, and the Brand settings warn.
func selectAsInviter(ctx context.Context, q *db.Queries, inv db.Invitation, userID int64) error {
	// The Brand before the user, the order in which a mandate change locks them: the other way round the two can deadlock.
	if _, err := q.LockBrandForMandate(ctx, inv.BrandID.Int64); err != nil {
		return err
	}
	inviter, err := q.LockUser(ctx, inv.InvitedBy.Int64)
	if err != nil || inviter.DisabledAt.Valid {
		return err
	}
	brand, err := brandAccess(ctx, q, access.Actor{UserID: inviter.ID}, inv.BrandID.Int64)
	if err != nil || access.AuthorizeBrand(brand.HeldRoles, access.ManageMandate) != nil {
		return err
	}
	return mandate.Select(ctx, q, inviter.ID, inv.BrandID.Int64, userID, inv.Role.String)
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
