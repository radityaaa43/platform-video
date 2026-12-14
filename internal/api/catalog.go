package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/cost"
	"github.com/radityaaa43/platform-video/internal/db"
)

type skuJSON struct {
	ID        int64  `json:"id"`
	ProductID int64  `json:"productId"`
	Name      string `json:"name"`
}

type productJSON struct {
	ID   int64     `json:"id"`
	Name string    `json:"name"`
	SKUs []skuJSON `json:"skus"`
}

func toSkuJSON(k catalog.SKU) skuJSON { return skuJSON{ID: k.ID, ProductID: k.ProductID, Name: k.Name} }

func toProductJSON(p catalog.Product) productJSON {
	out := productJSON{ID: p.ID, Name: p.Name, SKUs: []skuJSON{}}
	for _, k := range p.SKUs {
		out.SKUs = append(out.SKUs, toSkuJSON(k))
	}
	return out
}

// pathID reads an int64 path segment; an unparsable one names nothing, so it is a 404.
func pathID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return id
}

func (s *server) listMyBrands(w http.ResponseWriter, r *http.Request) {
	rows, err := s.cat.ListMyBrands(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type myBrand struct {
		ID         int64        `json:"id"`
		ClientID   int64        `json:"clientId"`
		ClientName string       `json:"clientName"`
		Name       string       `json:"name"`
		Roles      []string     `json:"roles"`
		Cost       *cost.Totals `json:"cost,omitempty"` // only for roles that may see cost
	}
	totals, err := cost.Brands(r.Context(), db.New(s.ids.Pool), actor(r), 0, 0)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	brands := []myBrand{}
	for _, b := range rows {
		m := myBrand{ID: b.ID, ClientID: b.ClientID, ClientName: b.ClientName, Name: b.Name, Roles: b.Roles}
		if access.AuthorizeBrand(b.Roles, access.ReadCost) == nil {
			t := totals[b.ID]
			m.Cost = &t
		}
		brands = append(brands, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"brands": brands})
}

type searchHitJSON struct {
	Type       string `json:"type"`
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Context    string `json:"context,omitempty"`
	BrandID    int64  `json:"brandId"`
	BrandName  string `json:"brandName"`
	ClientName string `json:"clientName"`
	ProductID  int64  `json:"productId"`
	SKUID      *int64 `json:"skuId,omitempty"`
	Version    *int32 `json:"version,omitempty"`
}

// queryInt reads an integer query parameter; absent gives def, unparsable gives -1 (invalid for every caller here).
func queryInt(r *http.Request, name string, def int) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}
	return n
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	limit, offset := queryInt(r, "limit", 20), queryInt(r, "offset", 0)
	res, err := s.cat.Search(r.Context(), actor(r), r.URL.Query().Get("q"), limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	hits := make([]searchHitJSON, 0, len(res.Hits))
	for _, h := range res.Hits {
		hit := searchHitJSON{Type: h.Kind, ID: h.ID, Name: h.Name, Context: h.Context, BrandID: h.BrandID, BrandName: h.BrandName, ClientName: h.ClientName, ProductID: h.ProductID}
		if h.SkuID.Valid {
			hit.SKUID = &h.SkuID.Int64
		}
		if h.Version.Valid {
			hit.Version = &h.Version.Int32
		}
		hits = append(hits, hit)
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": res.Total, "limit": limit, "offset": offset, "results": hits})
}

func (s *server) listProducts(w http.ResponseWriter, r *http.Request) {
	c, err := s.cat.List(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	products := []productJSON{}
	for _, p := range c.Products {
		products = append(products, toProductJSON(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":     brandJSON{ID: c.Brand.ID, ClientID: c.Brand.ClientID, Name: c.Brand.Name},
		"canManage": c.CanManage,
		"products":  products,
	})
}

func (s *server) createProduct(w http.ResponseWriter, r *http.Request) {
	var in nameBody
	if !decode(w, r, &in) {
		return
	}
	p, err := s.cat.CreateProduct(r.Context(), actor(r), brandID(r), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toProductJSON(p))
}

func (s *server) getProduct(w http.ResponseWriter, r *http.Request) {
	p, err := s.cat.GetProduct(r.Context(), actor(r), brandID(r), pathID(r, "productID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProductJSON(p))
}

func (s *server) createSKU(w http.ResponseWriter, r *http.Request) {
	var in nameBody
	if !decode(w, r, &in) {
		return
	}
	k, err := s.cat.CreateSKU(r.Context(), actor(r), brandID(r), pathID(r, "productID"), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSkuJSON(k))
}

func (s *server) getSKU(w http.ResponseWriter, r *http.Request) {
	k, err := s.cat.GetSKU(r.Context(), actor(r), brandID(r), pathID(r, "skuID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSkuJSON(k))
}
