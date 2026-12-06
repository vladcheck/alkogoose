// Package gateway implements the BFF HTTP gateway on :8080.
package gateway

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Server wires the Store, auth Manager, and HTTP routes.
type Server struct {
	Store         store.Store
	Auth          *auth.Manager
	WebhookSecret string
	// VibeEmbedder enables vector-augmented recommendations. Nil means
	// dict-only mode (tests, memory store, TEI down).
	VibeEmbedder vibe.Embedder
	VibePicker   *vibe.ChatPicker
	// CatalogPub publishes product.created/updated after admin writes
	// (ADR-0005). Nil means publishing is disabled (tests, services
	// without Kafka).
	CatalogPub events.CatalogPublisher
	// Logger receives the request-log lines. Nil falls back to
	// slog.Default(); cmd/gateway injects a JSON-stdout logger so every
	// line is machine-parsable (ADR-0004).
	Logger *slog.Logger
	mux    *http.ServeMux
}

// RouteGroup selects which domain routes a Server registers (ADR-0005).
// Each microservice binary constructs a Server with exactly its group.
type RouteGroup int

const (
	GroupIdentity RouteGroup = 1 << iota
	GroupCatalog
	GroupOrders
	GroupVibe
	// GroupAll registers every route: the embedded gateway mode.
	GroupAll = GroupIdentity | GroupCatalog | GroupOrders | GroupVibe
)

// New builds a Server and registers all routes.
func New(st store.Store, am *auth.Manager, webhookSecret string) *Server {
	return NewWithGroups(st, am, webhookSecret, GroupAll)
}

// NewWithGroups builds a Server registering only the given route groups.
func NewWithGroups(
	st store.Store,
	am *auth.Manager,
	webhookSecret string,
	groups RouteGroup,
) *Server {
	// VibeEmbedder stays nil here: the service main sets it when configured.
	s := &Server{
		Store:         st,
		Auth:          am,
		WebhookSecret: webhookSecret,
		VibeEmbedder:  nil,
		VibePicker:    nil,
		CatalogPub:    nil,
		Logger:        slog.Default(),
		mux:           http.NewServeMux(),
	}
	s.routesGroups(groups)

	return s
}

// Handler returns the HTTP handler chain: the OTel span+RED-metrics
// middleware (W3C traceparent extraction so future browser spans join;
// providers are the global ones InitOTel set, or noop when telemetry is
// off), the request log, then the 405-JSON rewrite and the mux.
func (s *Server) Handler() http.Handler {
	return otelhttp.NewHandler(s.requestLog(s.json405Handler()), "gateway",
		otelhttp.WithSpanNameFormatter(routeSpanName))
}

// logger returns the injected logger, falling back to slog.Default() for
// Server values built as struct literals (nil field).
func (s *Server) logger() *slog.Logger {
	if s.Logger == nil {
		return slog.Default()
	}

	return s.Logger
}

// json405Handler buffers each mux response so a bare 405 can be replaced
// with a JSON body.
func (s *Server) json405Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{header: make(http.Header), body: nil, code: 0, wroteJSON: false}
		s.mux.ServeHTTP(rec, r)
		if rec.code == http.StatusMethodNotAllowed && !rec.wroteJSON {
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")

			return
		}
		for k, vv := range rec.header {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		if rec.code != 0 {
			w.WriteHeader(rec.code)
		}
		_, _ = w.Write(rec.body)
	})
}

// statusRecorder buffers the mux response so a 405 can be replaced with JSON.
type statusRecorder struct {
	header    http.Header
	body      []byte
	code      int
	wroteJSON bool
}

func (r *statusRecorder) Header() http.Header { return r.header }

func (r *statusRecorder) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.code == 0 {
		r.code = http.StatusOK
	}
	if len(b) > 0 && r.header.Get("Content-Type") == "application/json" {
		r.wroteJSON = true
	}
	r.body = append(r.body, b...)

	return len(b), nil
}

func (s *Server) routesGroups(g RouteGroup) {
	m := s.mux
	s.publicRoutes(m, g)
	s.authenticatedRoutes(m, g)
	s.adminRoutes(m, g)
}

func (s *Server) publicRoutes(m *http.ServeMux, g RouteGroup) {
	if g&GroupIdentity != 0 {
		m.HandleFunc("POST /v1/auth/register", s.handleRegister)
		m.HandleFunc("POST /v1/auth/login", s.handleLogin)
		m.HandleFunc("POST /v1/auth/refresh", s.handleRefresh)
		m.HandleFunc("POST /v1/auth/logout", s.handleLogout)
	}
	if g&GroupCatalog != 0 {
		m.HandleFunc("GET /v1/catalog", s.handleCatalogList)
		m.HandleFunc("GET /v1/catalog/{id}", s.handleCatalogGet)
		m.HandleFunc("GET /v1/shops", s.handleShopList)
	}
	// Env-only, store-free: registered in every mode, including the thin proxy.
	m.HandleFunc("GET /telemetry-config", s.handleTelemetryConfig)
	if g&GroupVibe != 0 {
		m.HandleFunc("POST /v1/vibe/recommendations", s.handleRecommend)
		m.HandleFunc("GET /v1/vibe/occasions", s.handleOccasions)
	}
	if g&GroupOrders != 0 {
		m.HandleFunc("POST /v1/webhooks/payment", s.handleWebhook)
	}
}

func (s *Server) authenticatedRoutes(m *http.ServeMux, g RouteGroup) {
	authn := s.Auth.RequireAuth
	if g&GroupIdentity != 0 {
		m.Handle("GET /v1/me", authn(http.HandlerFunc(s.handleMe)))
		m.Handle("PATCH /v1/me", authn(http.HandlerFunc(s.handleMePatch)))
		m.Handle("DELETE /v1/me", authn(http.HandlerFunc(s.handleMeDelete)))
		m.Handle("POST /v1/me/addresses", authn(http.HandlerFunc(s.handleAddrAdd)))
		m.Handle("DELETE /v1/me/addresses/{id}", authn(http.HandlerFunc(s.handleAddrDel)))
		m.Handle("GET /v1/users/{id}", authn(http.HandlerFunc(s.handleUserPublic)))
	}
	if g&GroupOrders != 0 {
		m.Handle("GET /v1/cart", authn(http.HandlerFunc(s.handleCartGet)))
		m.Handle("PUT /v1/cart", authn(http.HandlerFunc(s.handleCartPut)))
		m.Handle("PUT /v1/cart/shop", authn(http.HandlerFunc(s.handleCartShopSet)))
		m.Handle("POST /v1/cart/sync", authn(http.HandlerFunc(s.handleCartSync)))
		m.Handle("DELETE /v1/cart", authn(http.HandlerFunc(s.handleCartClear)))
		m.Handle("POST /v1/orders", authn(http.HandlerFunc(s.handleOrderCreate)))
		m.Handle("GET /v1/orders", authn(http.HandlerFunc(s.handleOrderList)))
		m.Handle("GET /v1/orders/{id}", authn(http.HandlerFunc(s.handleOrderGet)))
		m.Handle("POST /v1/orders/{id}/cancel", authn(http.HandlerFunc(s.handleOrderCancel)))
		m.Handle("POST /v1/orders/{id}/pay", authn(http.HandlerFunc(s.handleOrderPay)))
		m.Handle("POST /v1/orders/{id}/recreate", authn(http.HandlerFunc(s.handleOrderRecreate)))
	}
	if g&GroupVibe != 0 {
		m.Handle(
			"POST /v1/vibe/recommendations/{id}/feedback",
			authn(http.HandlerFunc(s.handleFeedback)),
		)
	}
	if g&GroupCatalog != 0 {
		m.Handle("POST /v1/uploads", authn(http.HandlerFunc(s.handleUploadCreate)))
		m.Handle("DELETE /v1/uploads/{id}", authn(http.HandlerFunc(s.handleUploadDelete)))
		m.Handle("POST /v1/uploads/{id}/confirm", authn(http.HandlerFunc(s.handleUploadConfirm)))
		m.Handle("PUT /v1/uploads/{id}/blob", authn(http.HandlerFunc(s.handleUploadBlobPut)))
		m.HandleFunc("GET /v1/uploads/{id}/blob", s.handleUploadBlobGet)
	}
}

func (s *Server) adminRoutes(m *http.ServeMux, g RouteGroup) {
	admin := func(h http.HandlerFunc) http.Handler { return s.Auth.RequireRole(auth.AdminRole, h) }
	if g&GroupIdentity != 0 {
		m.Handle("GET /v1/admin/users", admin(s.handleAdminUsers))
		m.Handle("GET /v1/admin/users/{id}", admin(s.handleAdminUserGet))
		m.Handle("POST /v1/admin/users/{id}/roles", admin(s.handleAdminRole))
	}
	if g&GroupCatalog != 0 {
		m.Handle("GET /v1/admin/products", admin(s.handleAdminProducts))
		m.Handle("POST /v1/admin/products", admin(s.handleAdminProductCreate))
		m.Handle("GET /v1/admin/products/{id}", admin(s.handleAdminProductGet))
		m.Handle("PATCH /v1/admin/products/{id}", admin(s.handleAdminProductPatch))
	}
	if g&GroupOrders != 0 {
		m.Handle("GET /v1/admin/orders", admin(s.handleAdminOrders))
		m.Handle("GET /v1/admin/orders/{id}", admin(s.handleAdminOrderGet))
		m.Handle("PATCH /v1/admin/orders/{id}/status", admin(s.handleAdminOrderStatus))
		m.Handle("POST /v1/admin/orders/{id}/refund", admin(s.handleAdminRefund))
	}
	m.HandleFunc("GET /{rest...}", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not_found", "route not found")
	})
}

// JSON helpers.

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	err := json.NewEncoder(w).Encode(v)
	if err != nil {
		// Headers are already written; nothing useful can be done mid-body.
		_ = err
	}
}

func writeErr(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]string{"code": errCode, "message": msg})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	return dec.Decode(v)
}

func queryInt(r *http.Request, name string, def int) int {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}

	return n
}

// parsePage validates page/page_size exactly like the catalog list.
func parsePage(r *http.Request) (int, int, string) {
	page := queryInt(r, "page", 1)
	size := queryInt(r, "page_size", 20)
	size = min(size, 100)
	if page < 1 {
		return 0, 0, "page must be >= 1"
	}
	if size < 1 {
		return 0, 0, "page_size must be >= 1"
	}

	return page, size, ""
}

func queryInt64(r *http.Request, name string, def int64, ok *bool) int64 {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return def
	}
	if ok != nil {
		*ok = true
	}

	return n
}

// View models matching swagger schemas.

type money struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// (page payloads are built inline as maps)

type userView struct {
	ID        string          `json:"id"`
	Email     string          `json:"email"`
	Roles     []auth.UserRole `json:"roles"`
	CreatedAt string          `json:"created_at"`
}

func toUserView(u store.User) userView {
	return userView{
		ID:        u.ID,
		Email:     u.Email,
		Roles:     []auth.UserRole{roleOf(u)},
		CreatedAt: u.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func roleOf(u store.User) auth.UserRole {
	return u.Role
}

func toCard(p store.Product) map[string]any {
	card := map[string]any{
		"id": p.ID, "name": p.Name, "kind": p.Kind,
		"price": map[string]any{"amount_minor": p.PriceMinor, "currency": p.Currency},
	}
	card["abv_mode"] = p.StrengthMode()
	card["non_alcoholic"] = p.NonAlcoholic
	if _, _, known := p.StrengthInterval(); known {
		card["abv_bp"] = p.AbvBp
	}
	if p.Brand != "" {
		card["brand"] = p.Brand
	}
	if len(p.PhotoURLs) > 0 {
		card["photo_url"] = p.PhotoURLs[0]
	}

	return card
}

func toDetail(p store.Product) map[string]any {
	detail := map[string]any{
		"id": p.ID, "name": p.Name, "description": p.Description,
		"kind": p.Kind, "brand": p.Brand, "abv_mode": p.StrengthMode(),
		"non_alcoholic": p.NonAlcoholic,
		"volume_ml":     p.VolumeMl, "vintage_year": p.VintageYear,
		"price": map[string]any{"amount_minor": p.PriceMinor, "currency": p.Currency},
		"tags":  p.Tags, "photo_urls": p.PhotoURLs, "in_stock": p.InStock,
	}
	if _, _, known := p.StrengthInterval(); known {
		detail["abv_bp"] = p.AbvBp
	}

	return detail
}

func toProduct(p store.Product) map[string]any {
	product := map[string]any{
		"id": p.ID, "sku": p.SKU, "name": p.Name, "description": p.Description,
		"kind": p.Kind, "brand": p.Brand, "abv_mode": p.StrengthMode(),
		"non_alcoholic": p.NonAlcoholic,
		"volume_ml":     p.VolumeMl, "vintage_year": p.VintageYear,
		"price": map[string]any{"amount_minor": p.PriceMinor, "currency": p.Currency},
		"tags":  p.Tags, "photo_urls": p.PhotoURLs, "in_stock": p.InStock,
		"created_at": p.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if _, _, known := p.StrengthInterval(); known {
		product["abv_bp"] = p.AbvBp
	}

	return product
}

func (s *Server) cartView(userID string) map[string]any {
	lines := s.Store.CartOf(userID)
	items := make([]any, 0, len(lines))
	var total int64
	for _, l := range lines {
		p, err := s.Store.ProductByID(l.ProductID)
		if err != nil {
			continue
		}
		total += int64(l.Qty) * p.PriceMinor
		items = append(items, map[string]any{
			"product_id": l.ProductID, "qty": l.Qty, "card": toCard(p),
		})
	}
	if items == nil {
		items = []any{}
	}
	view := map[string]any{
		"items":   items,
		"total":   map[string]any{"amount_minor": total, "currency": "RUB"},
		"shop_id": s.Store.CartShopOf(userID),
	}
	if shopID, ok := view["shop_id"].(string); ok && shopID != "" {
		for _, sh := range s.Store.ListShops() {
			if sh.ID == shopID {
				view["shop"] = map[string]any{
					"id": sh.ID, "name": sh.Name,
					"address_line": sh.AddressLine, "city": sh.City,
				}

				break
			}
		}
	}

	return view
}

func toOrderView(o store.Order) map[string]any {
	items := make([]any, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, map[string]any{
			"product_id": it.ProductID, "name": it.Name, "qty": it.Qty,
			"price": map[string]any{"amount_minor": it.PriceMinor, "currency": o.Currency},
		})
	}
	if items == nil {
		items = []any{}
	}

	return map[string]any{
		"id": o.ID, "status": o.Status, "shop_id": o.ShopID, "items": items,
		"total":        map[string]any{"amount_minor": o.TotalMinor, "currency": o.Currency},
		"address_line": o.AddressLine, "slot": o.Slot,
		"created_at": o.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (s *Server) orderWithPayment(o store.Order) map[string]any {
	v := toOrderView(o)
	pay, err := s.Store.PaymentByOrder(o.ID)
	if err != nil {
		v["payment"] = map[string]any{"id": "", "status": "pending", "provider": ""}

		return v
	}
	v["payment"] = map[string]any{"id": pay.ID, "status": pay.Status, "provider": pay.Provider}

	return v
}
