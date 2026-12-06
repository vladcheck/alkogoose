// Package store defines repository interfaces plus an in-memory
// implementation. Postgres wiring is out of scope; interfaces mirror
// the migration tables.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
)

// Domain errors.
var (
	ErrNotFound        = errors.New("not found")
	ErrConflict        = errors.New("conflict")
	ErrEmptyCart       = errors.New("cart is empty")
	ErrInvalidStrength = errors.New("invalid alcohol strength evidence")
	ErrSlotBusy        = errors.New("slot is busy")
	// ErrNoShop is returned when an operation needs the cart's picked shop
	// but none is picked yet.
	ErrNoShop = errors.New("no shop picked")
	// ErrUnpayable is returned when payment is attempted on an order marked
	// unpayable after losing a stock race; the conflicted order stays
	// unpayable and only RecreateOrder can spin a fresh order off the cart.
	ErrUnpayable = errors.New("order is unpayable")
	// ErrInsufficientStock is returned by MarkPaymentSucceeded when the
	// order's shop cannot fulfill every line. The payment stays pending and
	// no stock is decremented (all-or-nothing). Use errors.As for
	// *InsufficientStockError to name the dead lines and live counts.
	ErrInsufficientStock = errors.New("insufficient stock")
	// ErrShopConflict is returned by RecreateOrder when the cart is picked
	// to a different shop than the unpayable order's shop: the fresh order
	// would mix shops, so the caller must re-pick the order's shop first.
	ErrShopConflict = errors.New("cart shop differs from order shop")
)

// payment_pending → paid → delivering → delivered; losing a stock race
// marks it unpayable, buyer cancellation marks it cancelled.
const (
	orderStatusCreated        = "created"
	orderStatusPaymentPending = "payment_pending"
	orderStatusPaid           = "paid"
	orderStatusDelivering     = "delivering"
	orderStatusDelivered      = "delivered"
	orderStatusCancelled      = "cancelled"
	orderStatusUnpayable      = "unpayable"
)

// Payment statuses: where the money of exactly one order stands.
const (
	paymentStatusPending           = "pending"
	paymentStatusSucceeded         = "succeeded"
	paymentStatusRefunded          = "refunded"
	paymentStatusPartiallyRefunded = "partially_refunded"
)

// uploadStatusPending is the Media lifecycle entry state
// (pending-to-confirmed). It stays apart from Payment status on purpose:
// same wire word, different domain concept.
const uploadStatusPending = "pending"

// defaultCurrency is the Money currency code used when none is given.
const defaultCurrency = "RUB"

// seedCity is the demo dataset city shared by seed shops and addresses.
const seedCity = "Moscow"

//nolint:goconst,gochecknoglobals // This is a stub
var defaultOccasions = []Occasion{
	{Slug: "date", Title: "Romantic date"},
	{Slug: "party", Title: "Party with friends"},
	{Slug: "gift", Title: "Gift"},
}

// User is an account row.
type User struct {
	ID           string        `json:"id"`
	Email        string        `json:"email"`
	PasswordHash string        `json:"-"`
	Role         auth.UserRole `json:"role"`
	CreatedAt    time.Time     `json:"created_at"`
}

func (u User) RoleString() string {
	return u.Role
}

// Profile is the buyer profile row.
type Profile struct {
	UserID      string `json:"id"`
	FullName    string `json:"full_name"`
	Birthdate   string `json:"birthdate,omitempty"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	AvatarMedia string `json:"-"`
	AgeVerified bool   `json:"age_verified"`
}

// Address is a delivery address row.
type Address struct {
	ID        string `json:"id"`
	UserID    string `json:"-"`
	Label     string `json:"label"`
	Line      string `json:"line"`
	City      string `json:"city,omitempty"`
	Postal    string `json:"postal_code,omitempty"`
	IsDefault bool   `json:"is_default"`
}

// Product is a catalog row.
type Product struct {
	ID           string    `json:"id"`
	SKU          string    `json:"sku"`
	Name         string    `json:"name"`
	Description  string    `json:"description,omitempty"`
	Kind         string    `json:"kind"`
	Brand        string    `json:"brand,omitempty"`
	AbvBp        int       `json:"abv_bp,omitempty"`
	AbvMode      string    `json:"abv_mode,omitempty"`
	NonAlcoholic bool      `json:"non_alcoholic"`
	VolumeMl     int       `json:"volume_ml,omitempty"`
	VintageYear  int       `json:"vintage_year,omitempty"`
	PriceMinor   int64     `json:"price_minor"`
	Currency     string    `json:"currency"`
	Tags         []string  `json:"tags,omitempty"`
	PhotoURLs    []string  `json:"photo_urls,omitempty"`
	InStock      bool      `json:"in_stock"`
	CreatedAt    time.Time `json:"created_at"`
}

// Documented alcohol-strength evidence modes for Product.AbvMode.
const (
	AbvModeUnknown = "unknown"
	AbvModeExact   = "exact"
	AbvModeMax     = "max"
)

// StrengthInterval returns the documented alcohol-strength interval in basis points.
// Legacy positive values were declared strengths; legacy zero means unknown.
func (p Product) StrengthInterval() (int, int, bool) {
	switch p.AbvMode {
	case AbvModeExact:
		return p.AbvBp, p.AbvBp, true
	case AbvModeMax:
		return 0, p.AbvBp, true
	case "":
		if p.AbvBp > 0 {
			return p.AbvBp, p.AbvBp, true
		}
	}

	return 0, 0, false
}

// StrengthMode preserves the meaning of older in-process product literals.
func (p Product) StrengthMode() string {
	if p.AbvMode != "" {
		return p.AbvMode
	}
	if p.AbvBp > 0 {
		return AbvModeExact
	}

	return AbvModeUnknown
}

// ValidStrength verifies catalog evidence and the curated classification.
func (p Product) ValidStrength() bool {
	mode := p.StrengthMode()
	if p.AbvBp < 0 || p.AbvBp > 10000 ||
		(mode != AbvModeUnknown && mode != AbvModeExact && mode != AbvModeMax) {
		return false
	}
	if mode == AbvModeUnknown && p.AbvBp != 0 {
		return false
	}
	_, high, known := p.StrengthInterval()

	return !p.NonAlcoholic || known && high <= 50
}

// ProductFilter mirrors catalog query params.
type ProductFilter struct {
	Kind       string
	Brand      string
	MinPrice   int64
	MaxPrice   int64
	MinAbv     int
	MaxAbv     int
	MinVintage int
	MaxVintage int
	Query      string
	HasMin     bool
	HasMax     bool
}

// CartLine is one cart row.
type CartLine struct {
	ProductID string `json:"product_id"`
	Qty       int    `json:"qty"`
}

// StockShortage names one unfulfillable line: wanted qty versus live
// on-hand units at the relevant shop.
type StockShortage struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Want      int    `json:"want"`
	Have      int    `json:"have"`
}

// InsufficientStockError carries the dead lines behind ErrInsufficientStock.
type InsufficientStockError struct {
	Items []StockShortage `json:"dead_lines"`
}

func (e *InsufficientStockError) Error() string { return ErrInsufficientStock.Error() }

func (e *InsufficientStockError) Unwrap() error { return ErrInsufficientStock }

// CartSyncChange is one line adjusted by SyncCart: After == 0 means the
// line was dropped (out of stock), otherwise clamped down to live stock.
type CartSyncChange struct {
	ProductID string `json:"product_id"`
	Before    int    `json:"before_qty"`
	After     int    `json:"after_qty"`
}

// OrderItem is a snapshot line in an order.
type OrderItem struct {
	ProductID  string `json:"product_id"`
	Name       string `json:"name"`
	Qty        int    `json:"qty"`
	PriceMinor int64  `json:"price_minor"`
}

// Shop is a physical store fulfilling orders.
type Shop struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AddressLine string `json:"address_line"`
	City        string `json:"city"`
}

// Order is an order row.
type Order struct {
	ID          string      `json:"id"`
	UserID      string      `json:"user_id"`
	Status      string      `json:"status"`
	ShopID      string      `json:"shop_id,omitempty"`
	Items       []OrderItem `json:"items"`
	TotalMinor  int64       `json:"total_minor"`
	Currency    string      `json:"currency"`
	AddressLine string      `json:"address_line"`
	Slot        string      `json:"slot"`
	CreatedAt   time.Time   `json:"created_at"`
}

// OrderFilter selects orders for the administrative queue.
type OrderFilter struct {
	ShopID, Slot, Status, Query string
}

// Payment is a payment row.
type Payment struct {
	ID              string    `json:"id"`
	OrderID         string    `json:"order_id"`
	Provider        string    `json:"provider"`
	Status          string    `json:"status"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	ProviderPayment string    `json:"provider_payment_id,omitempty"`
	IdempotencyKey  string    `json:"idempotency_key"`
	CreatedAt       time.Time `json:"created_at"`
}

// Upload is an upload/media row.
type Upload struct {
	ID          string    `json:"id"`
	OwnerUserID string    `json:"owner_user_id"`
	ObjectKey   string    `json:"object_key"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

// Occasion is a static vibe occasion.
type Occasion struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

// Feedback is a vibe recommendation feedback row.
type Feedback struct {
	RequestID string `json:"request_id"`
	ProductID string `json:"product_id"`
	Rating    int    `json:"rating"`
	UserID    string `json:"user_id"`
}

// Store is the repository interface used by the gateway.
//
//nolint:interfacebloat
type Store interface {
	CreateUser(email, hash string, role auth.UserRole) (User, error)
	UserByID(id string) (User, error)
	UserByEmail(email string) (User, error)
	SetUserRole(id string, role auth.UserRole) (User, error)
	ListUsers(page, pageSize int) ([]User, int)
	ProfileOf(userID string) Profile
	UpdateProfile(userID string, fn func(*Profile)) Profile
	AddAddress(a Address) Address
	DeleteAddress(userID, id string) bool
	AddressesOf(userID string) []Address
	SeedProduct(p Product) Product
	CreateProduct(p Product) (Product, error)
	ProductByID(id string) (Product, error)
	ListProducts(f ProductFilter, page, pageSize int) ([]Product, int)
	UpdateProduct(id string, fn func(*Product)) (Product, error)
	ReplaceCart(userID string, lines []CartLine) error
	CartOf(userID string) []CartLine
	ClearCart(userID string)
	// CartShopOf returns the cart's picked shop id ("" when none picked).
	CartShopOf(userID string) string
	// SetCartShop picks the shop for the cart; switching to a different
	// shop wipes all lines (no carry-over). Unknown shop → ErrNotFound.
	SetCartShop(userID, shopID string) error
	// SyncCart revalidates cart lines against live stock at the picked
	// shop: over-qty lines are clamped, out-of-stock lines dropped. It
	// returns the lines before and after plus the per-line diff, and
	// persists the after set. With no shop picked it is a no-op.
	SyncCart(userID string) (before, after []CartLine, changes []CartSyncChange)
	SuggestSlot(busy string) string
	NotePaymentSucceeded(orderID string)
	// CreateOrderFromCart snapshots the cart at its picked shop into an
	// order whose address line is the shop's address snapshot. No shop
	// picked → ErrNoShop; out-of-stock lines are silently dropped, then an
	// emptied cart → ErrEmptyCart and remaining shortfalls →
	// *InsufficientStockError. Nothing is written on refusal.
	CreateOrderFromCart(userID, slot string) (Order, error)
	// RecreateOrder builds a fresh order from the current cart minus the
	// dead lines of an unpayable order. The conflicted order stays
	// unpayable; anything else → ErrConflict, strangers → ErrNotFound. A
	// cart picked to another shop than the order's → ErrShopConflict.
	RecreateOrder(userID, orderID, slot string) (Order, error)
	OrdersOf(userID string) []Order
	ListOrders(filter OrderFilter, page, pageSize int) ([]Order, int, error)
	OrderByID(id string) (Order, error)
	SetOrderStatus(id, status string) (Order, error)
	CancelOrder(userID, id string) (Order, error)
	CreatePayment(orderID string, amount int64, currency, provider string) (Payment, error)
	PaymentByID(id string) (Payment, error)
	PaymentByOrder(orderID string) (Payment, error)
	MarkPaymentSucceeded(paymentID, providerPayment string) error
	MarkPaymentRefunded(paymentID string, amountMinor int64) error
	CreateUpload(u Upload) Upload
	UploadByID(id string) (Upload, error)
	ConfirmUpload(id string) (Upload, error)
	DeleteUpload(id string) bool
	PutUploadBlob(id string, data []byte) error
	UploadBlob(id string) ([]byte, error)
	MarkUserAgeVerified(userID string)
	DeleteUser(userID string) error
	SeedAdmin(email, hash string) User
	ListOccasions() []Occasion
	RecordFeedback(f Feedback)
	Feedbacks() []Feedback
	// ListShops returns the seed shops in fixed fulfillment order.
	ListShops() []Shop
	// StockOf returns on-hand units for a product in a shop (0 when unknown).
	StockOf(productID, shopID string) int
	// SeedShops inserts the fixed shop roster plus stock cells for every
	// known product; idempotent, returns newly added shops.
	SeedShops() int
	// ClaimOutboxBatch returns up to limit unpublished outbox rows ordered
	// by ID ascending (the relay publish order). Implemented by both
	// backends; Postgres reads event_outbox, Memory its in-memory queue.
	ClaimOutboxBatch(ctx context.Context, limit int) ([]events.OutboxRecord, error)
	// MarkOutboxPublished stamps published_at on the given outbox IDs.
	// Empty ids is a no-op returning nil.
	MarkOutboxPublished(ctx context.Context, ids []int64) error
}

// outboxEventPayload marshals an OrderEvent for the outbox; the data map
// always carries v:"1" merged with the given keys (spec Contract table).
func outboxEventPayload(orderID, event string, data map[string]string) ([]byte, error) {
	if data == nil {
		data = map[string]string{}
	}
	data["v"] = "1"

	return json.Marshal(events.OrderEvent{
		Event:      event,
		OrderID:    orderID,
		OccurredAt: time.Now().UTC(),
		Data:       data,
	})
}
