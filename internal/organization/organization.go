// Package organization owns Clients, Brands and the Brand Assignment an Account Manager receives
// when creating a Brand (ADR 0008).
package organization

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

type Service struct {
	Pool *pgxpool.Pool
}

// ClientDetail is a Client with the Brands the actor may see.
type ClientDetail struct {
	ID     int64
	Name   string
	Brands []db.ListVisibleBrandsRow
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
	return ClientDetail{ID: c.ID, Name: c.Name, Brands: brands}, nil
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

func (s *Service) RenameClient(ctx context.Context, actor access.Actor, id int64, name string) (db.RenameClientRow, error) {
	if err := access.Authorize(actor, access.RenameClient); err != nil {
		return db.RenameClientRow{}, err
	}
	name, err := cleanName(name)
	if err != nil {
		return db.RenameClientRow{}, err
	}
	var c db.RenameClientRow
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		var err error
		if c, err = q.RenameClient(ctx, db.RenameClientParams{ID: id, Name: name}); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if isUniqueViolation(err) {
			return ErrNameTaken
		} else if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "client.renamed", SubjectType: "client", SubjectID: c.ID, Metadata: map[string]string{"name": c.Name}})
	})
	return c, err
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
