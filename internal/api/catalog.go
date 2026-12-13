package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/radityaaa43/platform-video/internal/catalog"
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

func toProductJSON(p catalog.Product) productJSON {
	out := productJSON{ID: p.ID, Name: p.Name, SKUs: []skuJSON{}}
	for _, k := range p.SKUs {
		out.SKUs = append(out.SKUs, skuJSON{ID: k.ID, ProductID: k.ProductID, Name: k.Name})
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
		ID         int64    `json:"id"`
		ClientID   int64    `json:"clientId"`
		ClientName string   `json:"clientName"`
		Name       string   `json:"name"`
		Roles      []string `json:"roles"`
	}
	brands := []myBrand{}
	for _, b := range rows {
		brands = append(brands, myBrand{ID: b.ID, ClientID: b.ClientID, ClientName: b.ClientName, Name: b.Name, Roles: b.Roles})
	}
	writeJSON(w, http.StatusOK, map[string]any{"brands": brands})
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
	writeJSON(w, http.StatusCreated, skuJSON{ID: k.ID, ProductID: k.ProductID, Name: k.Name})
}

func (s *server) getSKU(w http.ResponseWriter, r *http.Request) {
	k, err := s.cat.GetSKU(r.Context(), actor(r), brandID(r), pathID(r, "skuID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, skuJSON{ID: k.ID, ProductID: k.ProductID, Name: k.Name})
}
