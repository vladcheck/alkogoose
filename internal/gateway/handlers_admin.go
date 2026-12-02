package gateway

import (
	"net/http"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	pageN, size, errMsg := parsePage(r)
	if errMsg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", errMsg)

		return
	}
	users, total := s.Store.ListUsers(pageN, size)
	out := make([]any, 0, len(users))
	for _, u := range users {
		out = append(out, toUserView(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users": out,
		"page":  map[string]any{"page": pageN, "page_size": size, "total": total},
	})
}

func (s *Server) handleAdminUserGet(w http.ResponseWriter, r *http.Request) {
	u, err := s.Store.UserByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "user not found")

		return
	}
	p := s.Store.ProfileOf(u.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user": toUserView(u),
		"profile": map[string]any{
			"id": u.ID, "full_name": p.FullName, "birthdate": p.Birthdate,
			"avatar_url": p.AvatarURL, "age_verified": p.AgeVerified,
		},
	})
}

func (s *Server) handleAdminRole(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role auth.UserRole `json:"role"`
	}
	err := decodeJSON(
		r,
		&body,
	)
	if err != nil ||
		(body.Role != auth.BuyerRole && body.Role != auth.AdminRole) {
		writeErr(w, http.StatusBadRequest, "bad_request", "role must be buyer or admin")

		return
	}
	u, err := s.Store.SetUserRole(r.PathValue("id"), body.Role)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "user not found")

		return
	}
	writeJSON(w, http.StatusOK, toUserView(u))
}

func (s *Server) handleAdminProducts(w http.ResponseWriter, r *http.Request) {
	pageN, size, errMsg := parsePage(r)
	if errMsg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", errMsg)

		return
	}
	items, total := s.Store.ListProducts(store.ProductFilter{
		Kind: r.URL.Query().Get("kind"), Brand: r.URL.Query().Get("brand"),
		MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0, MinVintage: 0, MaxVintage: 0,
		Query: "", HasMin: false, HasMax: false,
	}, pageN, size)
	out := make([]any, 0, len(items))
	for _, p := range items {
		out = append(out, toProduct(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"products": out,
		"page":     map[string]any{"page": pageN, "page_size": size, "total": total},
	})
}

func (s *Server) handleAdminProductCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SKU           string   `json:"sku"`
		Name          string   `json:"name"`
		Description   string   `json:"description"`
		Kind          string   `json:"kind"`
		Brand         string   `json:"brand"`
		AbvBp         int      `json:"abv_bp"`
		VolumeMl      int      `json:"volume_ml"`
		VintageYear   int      `json:"vintage_year"`
		Price         *money   `json:"price"`
		Tags          []string `json:"tags"`
		PhotoMediaIDs []string `json:"photo_media_ids"`
	}
	err := decodeJSON(
		r,
		&body,
	)
	if err != nil || body.SKU == "" || body.Name == "" || body.Kind == "" ||
		body.Price == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "sku, name, kind and price are required")

		return
	}
	if body.Price.AmountMinor <= 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "price.amount_minor must be > 0")

		return
	}
	p, err := s.Store.CreateProduct(store.Product{
		ID: "", SKU: body.SKU, Name: body.Name, Description: body.Description,
		Kind: body.Kind, Brand: body.Brand, AbvBp: body.AbvBp,
		VolumeMl: body.VolumeMl, VintageYear: body.VintageYear,
		PriceMinor: body.Price.AmountMinor, Currency: body.Price.Currency,
		Tags: body.Tags, PhotoURLs: photoURLs(body.PhotoMediaIDs), InStock: true,
		CreatedAt: time.Time{},
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())

		return
	}
	writeJSON(w, http.StatusCreated, toProduct(p))
	s.refreshVibeEmbedding(r.Context(), p.ID)
}

func (s *Server) handleAdminProductGet(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.ProductByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "product not found")

		return
	}
	writeJSON(w, http.StatusOK, toProduct(p))
}

func (s *Server) handleAdminProductPatch(w http.ResponseWriter, r *http.Request) {
	var body productPatchBody
	err := decodeJSON(r, &body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	if body.Price != nil && body.Price.AmountMinor <= 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "price.amount_minor must be > 0")

		return
	}
	p, err := s.Store.UpdateProduct(r.PathValue("id"), func(pp *store.Product) {
		applyProductPatch(pp, body)
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "product not found")

		return
	}
	writeJSON(w, http.StatusOK, toProduct(p))
	s.refreshVibeEmbedding(r.Context(), p.ID)
}

type productPatchBody struct {
	Name          *string  `json:"name"`
	Description   *string  `json:"description"`
	Brand         *string  `json:"brand"`
	AbvBp         *int     `json:"abv_bp"`
	VolumeMl      *int     `json:"volume_ml"`
	VintageYear   *int     `json:"vintage_year"`
	Price         *money   `json:"price"`
	Tags          []string `json:"tags"`
	PhotoMediaIDs []string `json:"photo_media_ids"`
	InStock       *bool    `json:"in_stock"`
}

func applyProductPatch(pp *store.Product, body productPatchBody) {
	if body.Name != nil {
		pp.Name = *body.Name
	}
	if body.Description != nil {
		pp.Description = *body.Description
	}
	if body.Brand != nil {
		pp.Brand = *body.Brand
	}
	if body.AbvBp != nil {
		pp.AbvBp = *body.AbvBp
	}
	if body.VolumeMl != nil {
		pp.VolumeMl = *body.VolumeMl
	}
	if body.VintageYear != nil {
		pp.VintageYear = *body.VintageYear
	}
	if body.Price != nil {
		pp.PriceMinor = body.Price.AmountMinor
		if body.Price.Currency != "" {
			pp.Currency = body.Price.Currency
		}
	}
	if body.Tags != nil {
		pp.Tags = body.Tags
	}
	if body.PhotoMediaIDs != nil {
		pp.PhotoURLs = photoURLs(body.PhotoMediaIDs)
	}
	if body.InStock != nil {
		pp.InStock = *body.InStock
	}
}

func (s *Server) handleAdminOrderStatus(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status string `json:"status"`
	}
	err := decodeJSON(r, &body)
	if err != nil || body.Status == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "status is required")

		return
	}
	switch body.Status {
	case "created", "payment_pending", "paid", "delivering", "delivered", "cancelled":
	default:
		writeErr(w, http.StatusBadRequest, "bad_request", "unknown status")

		return
	}
	o, err := s.Store.SetOrderStatus(r.PathValue("id"), body.Status)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "order not found")

		return
	}
	writeJSON(w, http.StatusOK, toOrderView(o))
}

func (s *Server) handleAdminRefund(w http.ResponseWriter, r *http.Request) {
	o, err := s.Store.OrderByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "order not found")

		return
	}
	pay, err := s.Store.PaymentByOrder(o.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "no payment for order")

		return
	}
	if pay.Status != "succeeded" {
		writeErr(w, http.StatusBadRequest, "bad_request", "only succeeded payments can be refunded")

		return
	}
	var body struct {
		AmountMinor *int64 `json:"amount_minor"`
	}
	if r.ContentLength != 0 {
		err := decodeJSON(r, &body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

			return
		}
	}
	if body.AmountMinor != nil {
		if *body.AmountMinor < 0 {
			writeErr(w, http.StatusBadRequest, "bad_request", "amount_minor must be >= 0")

			return
		}
		if *body.AmountMinor > pay.AmountMinor {
			writeErr(w, http.StatusBadRequest, "bad_request", "amount_minor exceeds payment amount")

			return
		}
	}
	var amountMinor int64
	if body.AmountMinor != nil {
		amountMinor = *body.AmountMinor
	}
	err = s.Store.MarkPaymentRefunded(pay.ID, amountMinor)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())

		return
	}
	pay, _ = s.Store.PaymentByID(pay.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": pay.ID, "order_id": pay.OrderID, "provider": pay.Provider,
		"status":     pay.Status,
		"amount":     map[string]any{"amount_minor": pay.AmountMinor, "currency": pay.Currency},
		"created_at": pay.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

func photoURLs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, "/v1/uploads/"+id+"/blob")
	}

	return out
}
