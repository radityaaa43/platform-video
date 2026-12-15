package publication

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/instagram"
)

// TokenKeyLen is the length of the key that encrypts account tokens: AES-256.
const TokenKeyLen = 32

// connectionTTL is how long a person has between "Hubungkan Instagram" and the callback.
const connectionTTL = 10 * time.Minute

var (
	// ErrConnectionUnavailable means no Instagram client or no token key is configured.
	ErrConnectionUnavailable = errors.New("instagram connection is not configured")
	// ErrStateInvalid: the callback's state is unknown, used, expired or another person's.
	ErrStateInvalid = errors.New("connection state is invalid")
	// ErrConnectDenied: the person declined on Instagram.
	ErrConnectDenied = errors.New("connection was declined")
	// ErrConnectFailed: Instagram did not give a usable token or account name.
	ErrConnectFailed = errors.New("connection failed")
	// ErrNotConnected: the account is not connected through the API (any more).
	ErrNotConnected = errors.New("account is not connected")
	// ErrReconnectRequired: Instagram refused the renewal, or the stored token cannot be read: connect again.
	ErrReconnectRequired = errors.New("account must be connected again")
	// ErrProviderFailed: Instagram could not be asked; nothing changed.
	ErrProviderFailed = errors.New("instagram is unreachable")
)

// Instagram is the OAuth client; internal/instagram has the real one and the Fake.
type Instagram interface {
	AuthorizeLink(redirectURI, state string) string
	Exchange(ctx context.Context, redirectURI, code string) (instagram.Grant, error)
	Refresh(ctx context.Context, token string) (instagram.Grant, error)
}

// ParseTokenKey reads the base64 key of ACCOUNT_TOKEN_KEY.
func ParseTokenKey(s string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(key) != TokenKeyLen {
		return nil, errors.New("must be 32 random bytes, base64 encoded")
	}
	return key, nil
}

// shortcut: one key, no key id; rotating it means re-encrypting every row (or asking each account to connect again).
func aead(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// The account id is authenticated data, so a ciphertext copied onto another account's row does not open.
func tokenAAD(accountID int64) []byte {
	return []byte("brand_account:" + strconv.FormatInt(accountID, 10))
}

func seal(key []byte, accountID int64, token string) ([]byte, error) {
	g, err := aead(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, []byte(token), tokenAAD(accountID)), nil
}

func open(key []byte, accountID int64, blob []byte) (string, error) {
	g, err := aead(key)
	if err != nil || len(blob) < g.NonceSize() {
		return "", ErrReconnectRequired
	}
	plain, err := g.Open(nil, blob[:g.NonceSize()], blob[g.NonceSize():], tokenAAD(accountID))
	if err != nil {
		return "", ErrReconnectRequired
	}
	return string(plain), nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) available() error {
	if s.Instagram == nil || len(s.TokenKey) != TokenKeyLen || s.RedirectURI == "" {
		return ErrConnectionUnavailable
	}
	return nil
}

// instagramName is what Instagram allows in a username; a name outside it is not stored.
var instagramName = regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`)

func hashState(state string) []byte {
	h := sha256.Sum256([]byte(state))
	return h[:]
}

// StartConnection begins connecting an Instagram account to the Brand and returns the Instagram login the person goes to.
func (s *Service) StartConnection(ctx context.Context, actor access.Actor, brandID int64) (string, error) {
	if err := authorize(ctx, db.New(s.Pool), actor, brandID, access.ConnectAccounts); err != nil {
		return "", err
	}
	if err := s.available(); err != nil {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	state := base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.DeleteExpiredConnectionStates(ctx, pgtype.Timestamptz{Time: now, Valid: true}); err != nil {
			return err
		}
		return q.InsertConnectionState(ctx, db.InsertConnectionStateParams{StateHash: hashState(state), BrandID: brandID, UserID: actor.UserID, ExpiresAt: pgtype.Timestamptz{Time: now.Add(connectionTTL), Valid: true}})
	})
	if err != nil {
		return "", err
	}
	return s.Instagram.AuthorizeLink(s.RedirectURI, state), nil
}

// CompleteConnection finishes what StartConnection began: the state from the callback names the Brand and must be the actor's
// own; the code (empty when the person declined) is traded for a token, the account name is checked, and the account is
// recorded in mode "api" with its token encrypted. The Brand's id is returned whenever the state was good, to send the
// person back to its page.
func (s *Service) CompleteConnection(ctx context.Context, actor access.Actor, state, code string) (int64, Account, error) {
	if err := s.available(); err != nil {
		return 0, Account{}, err
	}
	q := db.New(s.Pool)
	pending, err := q.ConsumeConnectionState(ctx, db.ConsumeConnectionStateParams{StateHash: hashState(state), Now: pgtype.Timestamptz{Time: s.now(), Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && pending.UserID != actor.UserID {
		return 0, Account{}, ErrStateInvalid
	} else if err != nil {
		return 0, Account{}, err
	}
	brandID := pending.BrandID
	if err := authorize(ctx, q, actor, brandID, access.ConnectAccounts); err != nil {
		return 0, Account{}, err
	}
	if code == "" {
		return brandID, Account{}, ErrConnectDenied
	}
	grant, err := s.Instagram.Exchange(ctx, s.RedirectURI, code)
	if err != nil || !instagramName.MatchString(grant.Username) || grant.AccessToken == "" || grant.ExpiresIn <= 0 {
		slog.WarnContext(ctx, "instagram connection failed", "brand_id", brandID, "error", err) // the client's errors carry no token
		return brandID, Account{}, ErrConnectFailed
	}
	var out Account
	now := s.now()
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.UpsertInstagramAccount(ctx, db.UpsertInstagramAccountParams{BrandID: brandID, Handle: grant.Username, CreatedBy: actor.UserID})
		if err != nil {
			return err
		}
		blob, err := seal(s.TokenKey, row.ID, grant.AccessToken)
		if err != nil {
			return err
		}
		expires := now.Add(grant.ExpiresIn)
		if err := q.UpsertAccountConnection(ctx, db.UpsertAccountConnectionParams{AccountID: row.ID, BrandID: brandID, TokenCiphertext: blob, TokenExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true}, ConnectedBy: actor.UserID, Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return err
		}
		out = Account{ID: row.ID, Channel: "instagram", Handle: grant.Username, Mode: "api", CreatedAt: ts(row.CreatedAt), TokenExpiresAt: &expires}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "brand_account.connected", Brand: brandID, SubjectType: "brand_account", SubjectID: row.ID,
			Metadata: map[string]string{"channel": "instagram", "handle": grant.Username, "mode": "api"}})
	})
	return brandID, out, err
}

// RenewConnection asks Instagram for another period on the account's token. Instagram refuses it (ErrReconnectRequired) for a
// token that has expired, was revoked or is under a day old.
func (s *Service) RenewConnection(ctx context.Context, actor access.Actor, brandID, accountID int64) (Account, error) {
	if err := s.available(); err != nil {
		return Account{}, err
	}
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID, access.ConnectAccounts); err != nil {
		return Account{}, err
	}
	acct, err := q.GetAccount(ctx, db.GetAccountParams{ID: accountID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, access.ErrNotVisible
	} else if err != nil {
		return Account{}, err
	}
	conn, err := q.GetAccountConnection(ctx, db.GetAccountConnectionParams{AccountID: accountID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotConnected
	} else if err != nil {
		return Account{}, err
	}
	token, err := open(s.TokenKey, accountID, conn.TokenCiphertext)
	if err != nil {
		return Account{}, err
	}
	grant, err := s.Instagram.Refresh(ctx, token) // outside any transaction: it is a network call
	if errors.Is(err, instagram.ErrRejected) {
		return Account{}, ErrReconnectRequired
	} else if err != nil {
		slog.WarnContext(ctx, "instagram renewal failed", "brand_id", brandID, "account_id", accountID, "error", err)
		return Account{}, ErrProviderFailed
	}
	blob, err := seal(s.TokenKey, accountID, grant.AccessToken)
	if err != nil {
		return Account{}, err
	}
	now := s.now()
	expires := now.Add(grant.ExpiresIn)
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.GetAccountForUpdate(ctx, db.GetAccountForUpdateParams{ID: accountID, BrandID: brandID}); err != nil {
			return err
		}
		n, err := q.RenewAccountConnection(ctx, db.RenewAccountConnectionParams{AccountID: accountID, BrandID: brandID, TokenCiphertext: blob, PreviousCiphertext: conn.TokenCiphertext,
			TokenExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true}, Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if err != nil {
			return err
		}
		if n == 0 { // revoked or connected again while Instagram was asked
			return ErrNotConnected
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "brand_account.renewed", Brand: brandID, SubjectType: "brand_account", SubjectID: accountID,
			Metadata: map[string]string{"channel": acct.Channel, "handle": acct.Handle}})
	})
	if err != nil {
		return Account{}, err
	}
	return Account{ID: accountID, Channel: acct.Channel, Handle: acct.Handle, Mode: "api", CreatedAt: ts(acct.CreatedAt), TokenExpiresAt: &expires}, nil
}

// RevokeConnection forgets the account's token and returns the account to mode "manual". Its Publication Packages stay.
// Instagram has no call to revoke a token: the person removes the app in Instagram's settings to end the consent there too.
func (s *Service) RevokeConnection(ctx context.Context, actor access.Actor, brandID, accountID int64) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, access.ConnectAccounts); err != nil {
			return err
		}
		acct, err := q.GetAccountForUpdate(ctx, db.GetAccountForUpdateParams{ID: accountID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		n, err := q.DeleteAccountConnection(ctx, db.DeleteAccountConnectionParams{AccountID: accountID, BrandID: brandID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotConnected
		}
		if err := q.SetAccountManual(ctx, db.SetAccountManualParams{ID: accountID, BrandID: brandID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "brand_account.revoked", Brand: brandID, SubjectType: "brand_account", SubjectID: accountID,
			Metadata: map[string]string{"channel": acct.Channel, "handle": acct.Handle}})
	})
}
