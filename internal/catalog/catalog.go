// Package catalog owns a Brand's Products and SKUs. Every query is scoped by brand_id, and the Access module
// decides who may read or change them (ADR 0008).
package catalog

import (
	"context"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/storage"
)

const maxName = 100

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrNameTaken    = errors.New("name already used")
)

type Service struct {
	Pool    *pgxpool.Pool
	Storage storage.Storage // Product Reference Pack files
	Studies StudyQueue      // queues Character Studies; set by the API from its insert-only Runner
	Traits  TraitExtractor  // runs Step 02 on a reference photo; nil means trait extraction answers 503
}

type SKU = db.ListBrandSKUsRow

type Product struct {
	ID   int64
	Name string
	SKUs []SKU
}

// Catalog is a Brand's Products with their SKUs, and whether the actor may add to them.
type Catalog struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	Products  []Product
}

// authorize loads the Brand with the actor's roles on it and asks the Access module. A Brand that does not
// exist is not visible to anyone.
func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, action access.BrandAction) (db.GetBrandAccessRow, error) {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return brand, access.ErrNotVisible
	}
	if err != nil {
		return brand, err
	}
	return brand, access.AuthorizeBrand(brand.HeldRoles, action)
}

// ListMyBrands returns the Brands the actor is assigned to: nothing else, an Agency Admin included.
func (s *Service) ListMyBrands(ctx context.Context, actor access.Actor) ([]db.ListMyBrandsRow, error) {
	return db.New(s.Pool).ListMyBrands(ctx, actor.UserID)
}

// MaxSearchLimit is the largest page a search returns.
const MaxSearchLimit = 100

// SearchResult is one page of matches and the number of matches over all pages.
type SearchResult struct {
	Total int64
	Hits  []db.SearchCatalogRow
}

// Search finds Products, SKUs and reference files whose name contains term, in the Brands where the actor holds a
// role that may read the catalog. Brand scope, pagination and total are all computed in SQL.
func (s *Service) Search(ctx context.Context, actor access.Actor, term string, limit, offset int) (SearchResult, error) {
	term, err := cleanName(term)
	if err != nil || limit < 1 || limit > MaxSearchLimit || offset < 0 || offset > math.MaxInt32 {
		return SearchResult{}, ErrInvalidInput
	}
	q := db.New(s.Pool)
	arg := db.SearchCatalogParams{UserID: actor.UserID, Roles: access.RolesFor(access.ReadCatalog), Term: term, PageSize: int32(limit), PageOffset: int32(offset)}
	rows, err := q.SearchCatalog(ctx, arg)
	if err != nil {
		return SearchResult{}, err
	}
	if len(rows) == 0 && offset > 0 {
		// A page past the end carries no total: ask for the first row to learn it.
		arg.PageSize, arg.PageOffset = 1, 0
		first, err := q.SearchCatalog(ctx, arg)
		if err != nil || len(first) == 0 {
			return SearchResult{Hits: []db.SearchCatalogRow{}}, err
		}
		return SearchResult{Total: first[0].Total, Hits: []db.SearchCatalogRow{}}, nil
	}
	out := SearchResult{Hits: rows}
	if len(rows) > 0 {
		out.Total = rows[0].Total
	}
	return out, nil
}

func (s *Service) List(ctx context.Context, actor access.Actor, brandID int64) (Catalog, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadCatalog)
	if err != nil {
		return Catalog{}, err
	}
	products, err := q.ListBrandProducts(ctx, brandID)
	if err != nil {
		return Catalog{}, err
	}
	skus, err := q.ListBrandSKUs(ctx, brandID)
	if err != nil {
		return Catalog{}, err
	}
	out := Catalog{Brand: brand, CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManageCatalog) == nil, Products: make([]Product, 0, len(products))}
	byID := map[int64]int{}
	for _, p := range products {
		byID[p.ID] = len(out.Products)
		out.Products = append(out.Products, Product{ID: p.ID, Name: p.Name, SKUs: []SKU{}})
	}
	for _, k := range skus {
		// The two reads are not one snapshot: a SKU whose Product was created in between is left for the next read.
		if i, ok := byID[k.ProductID]; ok {
			out.Products[i].SKUs = append(out.Products[i].SKUs, k)
		}
	}
	return out, nil
}

func (s *Service) GetProduct(ctx context.Context, actor access.Actor, brandID, productID int64) (Product, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ReadCatalog); err != nil {
		return Product{}, err
	}
	p, err := q.GetProduct(ctx, db.GetProductParams{ID: productID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, access.ErrNotVisible
	}
	if err != nil {
		return Product{}, err
	}
	skus, err := q.ListProductSKUs(ctx, db.ListProductSKUsParams{ProductID: productID, BrandID: brandID})
	if err != nil {
		return Product{}, err
	}
	out := Product{ID: p.ID, Name: p.Name, SKUs: make([]SKU, len(skus))}
	for i, k := range skus {
		out.SKUs[i] = SKU(k)
	}
	return out, nil
}

func (s *Service) GetSKU(ctx context.Context, actor access.Actor, brandID, skuID int64) (SKU, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ReadCatalog); err != nil {
		return SKU{}, err
	}
	k, err := q.GetSKU(ctx, db.GetSKUParams{ID: skuID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return SKU{}, access.ErrNotVisible
	}
	return SKU(k), err
}

func (s *Service) CreateProduct(ctx context.Context, actor access.Actor, brandID int64, name string) (Product, error) {
	var out Product
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageCatalog); err != nil {
			return err
		}
		name, err := cleanName(name)
		if err != nil {
			return err
		}
		p, err := q.CreateProduct(ctx, db.CreateProductParams{BrandID: brandID, Name: name})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		out = Product{ID: p.ID, Name: p.Name, SKUs: []SKU{}}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "product.created", Brand: brandID, SubjectType: "product", SubjectID: p.ID, Metadata: map[string]string{"name": p.Name}})
	})
	return out, err
}

func (s *Service) CreateSKU(ctx context.Context, actor access.Actor, brandID, productID int64, name string) (SKU, error) {
	var out SKU
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageCatalog); err != nil {
			return err
		}
		name, err := cleanName(name)
		if err != nil {
			return err
		}
		// The Product must be in this Brand: another Brand's Product is as missing as an unknown one.
		if _, err := q.GetProduct(ctx, db.GetProductParams{ID: productID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		k, err := q.CreateSKU(ctx, db.CreateSKUParams{BrandID: brandID, ProductID: productID, Name: name})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		out = SKU(k)
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "sku.created", Brand: brandID, SubjectType: "sku", SubjectID: k.ID, Metadata: map[string]string{"name": k.Name}})
	})
	return out, err
}

// cleanName trims a Product or SKU name and rejects empty or over-long ones.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxName {
		return "", ErrInvalidInput
	}
	return name, nil
}
