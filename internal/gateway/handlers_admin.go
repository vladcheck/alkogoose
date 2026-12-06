package gateway

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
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
	if kind := r.URL.Query().Get("kind"); kind != "" && !validProductKind(kind) {
		writeErr(w, http.StatusBadRequest, "bad_request", "unknown product kind")

		return
	}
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

//nolint:funlen // Sequential create validations mirror the patch path.
func (s *Server) handleAdminProductCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SKU           string   `json:"sku"`
		Name          string   `json:"name"`
		Description   string   `json:"description"`
		Kind          string   `json:"kind"`
		Brand         string   `json:"brand"`
		AbvBp         *int     `json:"abv_bp"`
		AbvMode       *string  `json:"abv_mode"`
		NonAlcoholic  bool     `json:"non_alcoholic"`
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
	if !validProductKind(body.Kind) {
		writeErr(w, http.StatusBadRequest, "bad_request", "unknown product kind")

		return
	}
	//nolint:exhaustruct_v5 // Partial probe validated before use.
	strength := store.Product{NonAlcoholic: body.NonAlcoholic}
	if body.AbvBp != nil {
		strength.AbvBp = *body.AbvBp
		strength.AbvMode = store.AbvModeExact
	}
	if body.AbvMode != nil {
		if (*body.AbvMode == store.AbvModeExact || *body.AbvMode == store.AbvModeMax) &&
			body.AbvBp == nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "known strength requires abv_bp")

			return
		}
		if *body.AbvMode == "" {
			writeErr(w, http.StatusBadRequest, "bad_request", "invalid alcohol strength evidence")

			return
		}
		strength.AbvMode = *body.AbvMode
	}
	if !strength.ValidStrength() {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid alcohol strength evidence")

		return
	}
	p, err := s.Store.CreateProduct(store.Product{
		ID:           "",
		SKU:          body.SKU,
		Name:         body.Name,
		Description:  body.Description,
		Kind:         body.Kind,
		Brand:        body.Brand,
		AbvBp:        strength.AbvBp,
		AbvMode:      strength.AbvMode,
		NonAlcoholic: strength.NonAlcoholic,
		VolumeMl:     body.VolumeMl,
		VintageYear:  body.VintageYear,
		PriceMinor:   body.Price.AmountMinor,
		Currency:     body.Price.Currency,
		Tags:         body.Tags,
		PhotoURLs:    photoURLs(body.PhotoMediaIDs),
		InStock:      true,
		CreatedAt:    time.Time{},
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())

		return
	}
	writeJSON(w, http.StatusCreated, toProduct(p))
	_ = s.refreshVibeEmbedding(r.Context(), p.ID)
	s.publishCatalogEvent(r.Context(), events.EventProductCreated, p.ID)
}

// publishCatalogEvent notifies vibe-service about a product write
// (ADR-0005). Best effort: failures only log — the vibe boot backfill
// covers the gap, and dict-only scoring covers the interim.
func (s *Server) publishCatalogEvent(ctx context.Context, event, productID string) {
	events.PublishCatalogBestEffort(ctx, s.CatalogPub, events.CatalogEvent{
		Event:      event,
		ProductID:  productID,
		OccurredAt: time.Now().UTC(),
	}, func(msg string, args ...any) { s.logger().Warn(msg, args...) })
}

//nolint:goconst // The product vocabulary is independent of Vibe scoring constants.
func validProductKind(kind string) bool {
	switch kind {
	case "wine",
		vibeBeer,
		"spirits",
		"liqueur",
		"champagne",
		"cider",
		"whiskey",
		"vodka",
		"cognac",
		"rum",
		"gin",
		"tequila",
		"vermouth",
		"sake",
		"mead",
		"bitter":
		return true
	default:
		return false
	}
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
	if body.AbvMode != nil &&
		(*body.AbvMode == "" || *body.AbvMode == store.AbvModeUnknown && body.AbvBp != nil && *body.AbvBp != 0) {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid alcohol strength evidence")

		return
	}
	current, err := s.Store.ProductByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "product not found")

		return
	}
	if body.AbvMode != nil &&
		(*body.AbvMode == store.AbvModeExact || *body.AbvMode == store.AbvModeMax) &&
		body.AbvBp == nil {
		if _, _, known := current.StrengthInterval(); !known {
			writeErr(w, http.StatusBadRequest, "bad_request", "known strength requires abv_bp")

			return
		}
	}
	applyProductPatch(&current, body)
	if !current.ValidStrength() {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid alcohol strength evidence")

		return
	}
	p, err := s.Store.UpdateProduct(r.PathValue("id"), func(pp *store.Product) {
		applyProductPatch(pp, body)
	})
	if err != nil {
		if errors.Is(err, store.ErrInvalidStrength) {
			writeErr(w, http.StatusBadRequest, "bad_request", "invalid alcohol strength evidence")

			return
		}
		writeErr(w, http.StatusNotFound, "not_found", "product not found")

		return
	}
	writeJSON(w, http.StatusOK, toProduct(p))
	_ = s.refreshVibeEmbedding(r.Context(), p.ID)
	s.publishCatalogEvent(r.Context(), events.EventProductUpdated, p.ID)
}

type productPatchBody struct {
	Name            *string  `json:"name"`
	Description     *string  `json:"description"`
	Brand           *string  `json:"brand"`
	AbvBp           *int     `json:"abv_bp"`
	AbvMode         *string  `json:"abv_mode"`
	NonAlcoholic    *bool    `json:"non_alcoholic"`
	VolumeMl        *int     `json:"volume_ml"`
	VintageYear     *int     `json:"vintage_year"`
	Price           *money   `json:"price"`
	Tags            []string `json:"tags"`
	PhotoMediaIDs   []string `json:"photo_media_ids"`
	RetainPhotoURLs []string `json:"retain_photo_urls"`
	InStock         *bool    `json:"in_stock"`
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
		pp.AbvMode = store.AbvModeExact
	}
	if body.AbvMode != nil {
		pp.AbvMode = *body.AbvMode
		if pp.AbvMode == store.AbvModeUnknown {
			pp.AbvBp = 0
		}
	}
	if body.NonAlcoholic != nil {
		pp.NonAlcoholic = *body.NonAlcoholic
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
		urls := make([]string, 0, len(body.RetainPhotoURLs)+len(body.PhotoMediaIDs))
		for _, retained := range body.RetainPhotoURLs {
			if slices.Contains(pp.PhotoURLs, retained) {
				urls = append(urls, retained)
			}
		}
		urls = append(urls, photoURLs(body.PhotoMediaIDs)...)
		pp.PhotoURLs = urls
	}
	if body.InStock != nil {
		pp.InStock = *body.InStock
	}
}

func (s *Server) handleAdminOrders(w http.ResponseWriter, r *http.Request) {
	page, size, msg := parsePage(r)
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)

		return
	}
	q := r.URL.Query()
	orders, total, err := s.Store.ListOrders(
		store.OrderFilter{
			ShopID: q.Get("shop_id"),
			Slot:   q.Get("slot"),
			Status: q.Get("status"),
			Query:  q.Get("q"),
		},
		page,
		size,
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "could not list orders")

		return
	}
	out := make([]any, 0, len(orders))
	for _, order := range orders {
		out = append(out, s.orderWithPayment(order))
	}
	writeJSON(
		w,
		http.StatusOK,
		map[string]any{
			"orders": out,
			"page":   map[string]any{"page": page, "page_size": size, "total": total},
		},
	)
}

func (s *Server) handleAdminOrderGet(w http.ResponseWriter, r *http.Request) {
	order, err := s.Store.OrderByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "order not found")

		return
	}
	writeJSON(w, http.StatusOK, s.orderWithPayment(order))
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
	var o store.Order
	if body.Status == "cancelled" {
		o, err = s.Store.OrderByID(r.PathValue("id"))
		if err == nil {
			o, err = s.Store.CancelOrder(o.UserID, o.ID)
		}
	} else {
		o, err = s.Store.SetOrderStatus(r.PathValue("id"), body.Status)
	}
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "conflict", "invalid order transition")

		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "order not found")

		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "could not update order")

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
