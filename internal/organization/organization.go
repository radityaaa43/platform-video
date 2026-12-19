// Package organization owns Clients, Brands and the Brand Assignment an Account Manager receives
// when creating a Brand (ADR 0008).
package organization

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

const maxName = 100

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrNotFound     = errors.New("not found")
	ErrNameTaken    = errors.New("name already used")
)

// InvalidError lists the Retention Policy fields that failed validation, by their JSON names.
type InvalidError struct{ Fields []string }

func (e *InvalidError) Error() string {
	return "invalid retention policy: " + strings.Join(e.Fields, ", ")
}

type Service struct {
	Pool *pgxpool.Pool
}

// ClientDetail is a Client with the Brands the actor may see. ContractEndDate is "YYYY-MM-DD"; both Retention Policy fields are nil when unset.
type ClientDetail struct {
	ID              int64
	Name            string
	ContractEndDate *string
	RetentionMonths *int32
	Brands          []db.ListVisibleBrandsRow
}

// ClientUpdate is a partial update of a Client. A nil Name or a nil (absent) raw field leaves that value as it is; a raw JSON null clears it.
type ClientUpdate struct {
	Name            *string         `json:"name"`
	ContractEndDate json.RawMessage `json:"contractEndDate"`
	RetentionMonths json.RawMessage `json:"retentionMonths"`
}

func (s *Service) ListClients(ctx context.Context, actor access.Actor) ([]db.ListClientSummariesRow, error) {
	if err := access.Authorize(actor, access.ListClients); err != nil {
		return nil, err
	}
	return db.New(s.Pool).ListClientSummaries(ctx, db.ListClientSummariesParams{AllBrands: access.SeesEveryBrand(actor), UserID: actor.UserID})
}

func (s *Service) GetClient(ctx context.Context, actor access.Actor, id int64) (ClientDetail, error) {
	if err := access.Authorize(actor, access.ListClients); err != nil {
		return ClientDetail{}, err
	}
	q := db.New(s.Pool)
	c, err := q.GetClient(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClientDetail{}, ErrNotFound
	}
	if err != nil {
		return ClientDetail{}, err
	}
	brands, err := q.ListVisibleBrands(ctx, db.ListVisibleBrandsParams{ClientID: id, AllBrands: access.SeesEveryBrand(actor), UserID: actor.UserID})
	if err != nil {
		return ClientDetail{}, err
	}
	d := ClientDetail{ID: c.ID, Name: c.Name, Brands: brands}
	if c.ContractEndDate.Valid {
		date := c.ContractEndDate.Time.Format(time.DateOnly)
		d.ContractEndDate = &date
	}
	if c.RetentionMonths.Valid {
		d.RetentionMonths = &c.RetentionMonths.Int32
	}
	return d, nil
}

func (s *Service) CreateClient(ctx context.Context, actor access.Actor, name string) (db.CreateClientRow, error) {
	if err := access.Authorize(actor, access.CreateClient); err != nil {
		return db.CreateClientRow{}, err
	}
	name, err := cleanName(name)
	if err != nil {
		return db.CreateClientRow{}, err
	}
	var c db.CreateClientRow
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		var err error
		if c, err = q.CreateClient(ctx, name); errors.Is(err, pgx.ErrNoRows) {
			return ErrNameTaken
		} else if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "client.created", SubjectType: "client", SubjectID: c.ID, Metadata: map[string]string{"name": c.Name}})
	})
	return c, err
}

// UpdateClient renames the Client and/or changes its Retention Policy in one transaction. Renaming is for an Agency Admin or Account Manager;
// the Retention Policy is for an Agency Admin only, and a request that names one of its fields is refused for anyone else, whatever the value.
// Each change of the policy is audited with the old and the new value; saving values that are already stored writes nothing.
func (s *Service) UpdateClient(ctx context.Context, actor access.Actor, id int64, in ClientUpdate) (db.LockClientRow, error) {
	policy := in.ContractEndDate != nil || in.RetentionMonths != nil
	if in.Name == nil && !policy {
		return db.LockClientRow{}, ErrInvalidInput
	}
	if in.Name != nil {
		if err := access.Authorize(actor, access.RenameClient); err != nil {
			return db.LockClientRow{}, err
		}
	}
	if policy {
		if err := access.Authorize(actor, access.SetRetentionPolicy); err != nil {
			return db.LockClientRow{}, err
		}
	}
	var name string
	if in.Name != nil {
		var err error
		if name, err = cleanName(*in.Name); err != nil {
			return db.LockClientRow{}, err
		}
	}
	date, months, err := readPolicy(in)
	if err != nil {
		return db.LockClientRow{}, err
	}
	var c db.LockClientRow
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		var err error
		if c, err = q.LockClient(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if in.Name != nil {
			r, err := q.RenameClient(ctx, db.RenameClientParams{ID: id, Name: name})
			if isUniqueViolation(err) {
				return ErrNameTaken
			} else if err != nil {
				return err
			}
			c.Name = r.Name
			if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "client.renamed", SubjectType: "client", SubjectID: c.ID, Metadata: map[string]string{"name": c.Name}}); err != nil {
				return err
			}
		}
		if !policy {
			return nil
		}
		old := c
		if in.ContractEndDate != nil {
			c.ContractEndDate = date
		}
		if in.RetentionMonths != nil {
			c.RetentionMonths = months
		}
		if dateText(c.ContractEndDate) == dateText(old.ContractEndDate) && c.RetentionMonths == old.RetentionMonths {
			return nil
		}
		if err := q.SetClientRetentionPolicy(ctx, db.SetClientRetentionPolicyParams{ID: id, ContractEndDate: c.ContractEndDate, RetentionMonths: c.RetentionMonths}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "client.retention_policy_changed", SubjectType: "client", SubjectID: c.ID, Metadata: map[string]string{
			"oldContractEndDate": dateText(old.ContractEndDate), "newContractEndDate": dateText(c.ContractEndDate),
			"oldRetentionMonths": monthsText(old.RetentionMonths), "newRetentionMonths": monthsText(c.RetentionMonths),
		}})
	})
	return c, err
}

// readPolicy parses the Retention Policy fields that are present: a calendar day and a positive whole number of months, or null to clear.
func readPolicy(in ClientUpdate) (date pgtype.Date, months pgtype.Int4, _ error) {
	var bad []string
	if in.ContractEndDate != nil && !isNull(in.ContractEndDate) {
		var text string
		_ = json.Unmarshal(in.ContractEndDate, &text) // not a string leaves text empty, which does not parse
		d, err := time.Parse(time.DateOnly, text)
		if err != nil {
			bad = append(bad, "contractEndDate")
		}
		date = pgtype.Date{Time: d, Valid: err == nil}
	}
	if in.RetentionMonths != nil && !isNull(in.RetentionMonths) {
		var n int64
		if json.Unmarshal(in.RetentionMonths, &n) != nil || n < 1 || n > math.MaxInt32 {
			bad = append(bad, "retentionMonths")
		}
		months = pgtype.Int4{Int32: int32(n), Valid: true}
	}
	if len(bad) > 0 {
		return date, months, &InvalidError{Fields: bad}
	}
	return date, months, nil
}

func isNull(raw json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("null")) }

// dateText and monthsText write a Retention Policy value for the audit trail; an unset value is empty.
func dateText(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

func monthsText(m pgtype.Int4) string {
	if !m.Valid {
		return ""
	}
	return strconv.Itoa(int(m.Int32))
}

// CreateBrand writes the Brand, the creator's account_manager Brand Assignment (Account Managers only)
// and their audit events in one transaction: a failure leaves none of them.
func (s *Service) CreateBrand(ctx context.Context, actor access.Actor, clientID int64, name string) (db.CreateBrandRow, error) {
	if err := access.Authorize(actor, access.CreateBrand); err != nil {
		return db.CreateBrandRow{}, err
	}
	name, err := cleanName(name)
	if err != nil {
		return db.CreateBrandRow{}, err
	}
	var b db.CreateBrandRow
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.GetClient(ctx, clientID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var err error
		if b, err = q.CreateBrand(ctx, db.CreateBrandParams{ClientID: clientID, Name: name}); errors.Is(err, pgx.ErrNoRows) {
			return ErrNameTaken
		} else if err != nil {
			return err
		}
		if err := q.InsertDefaultMandate(ctx, b.ID); err != nil { // the Brand Mandate starts at version 1
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "brand.created", Brand: b.ID, SubjectType: "brand", SubjectID: b.ID, Metadata: map[string]string{"name": b.Name}}); err != nil {
			return err
		}
		role, assigned := access.AssignmentOnBrandCreate(actor)
		if !assigned {
			return nil
		}
		if err := q.CreateBrandAssignment(ctx, db.CreateBrandAssignmentParams{UserID: actor.UserID, BrandID: b.ID, Role: role}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "brand_assignment.granted", Brand: b.ID, SubjectType: "brand", SubjectID: b.ID, Metadata: map[string]string{"userId": strconv.FormatInt(actor.UserID, 10), "role": role}})
	})
	return b, err
}

// cleanName trims a Client or Brand name and rejects empty or over-long ones.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxName {
		return "", ErrInvalidInput
	}
	return name, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
