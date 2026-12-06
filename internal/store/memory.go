package store

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
)

// Memory is a mutex-guarded in-memory Store implementation.
type Memory struct {
	mu           sync.RWMutex
	users        map[string]User
	byEmail      map[string]string
	profiles     map[string]*Profile
	addresses    map[string][]Address
	products     map[string]*Product
	skuIndex     map[string]string
	order        []string
	products_    []string
	carts        map[string][]CartLine
	cartShops    map[string]string
	orders       map[string]*Order
	payments     map[string]*Payment
	payByOrd     map[string]string
	uploads      map[string]*Upload
	blobs        map[string][]byte
	occasions    []Occasion
	feedback     []Feedback
	shops        []Shop
	shopIdx      map[string]int
	stock        map[stockKey]int
	outbox       []events.OutboxRecord
	outboxPub    map[int64]bool
	nextOutboxID int64
}

// NewMemory builds an empty Memory store.
func NewMemory() *Memory {
	return &Memory{
		mu: sync.RWMutex{}, users: make(map[string]User),
		byEmail: make(map[string]string), profiles: make(map[string]*Profile),
		addresses: make(map[string][]Address), products: make(map[string]*Product),
		skuIndex: make(map[string]string), order: nil, products_: nil,
		carts: make(map[string][]CartLine), cartShops: make(map[string]string),
		orders: make(map[string]*Order), payments: make(map[string]*Payment),
		payByOrd: make(map[string]string), uploads: make(map[string]*Upload),
		blobs: make(map[string][]byte), occasions: defaultOccasions,
		feedback: nil, shops: nil, shopIdx: make(map[string]int),
		stock: make(map[stockKey]int), outboxPub: make(map[int64]bool),
		outbox: nil, nextOutboxID: 0,
	}
}

func (m *Memory) CreateUser(email, hash string, role auth.UserRole) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, dup := m.byEmail[strings.ToLower(email)]; dup {
		return User{}, ErrConflict
	}
	u := User{
		ID:           uuid.NewString(),
		Email:        email,
		PasswordHash: hash,
		Role:         role,
		CreatedAt:    time.Now().UTC(),
	}
	m.users[u.ID] = u
	m.byEmail[strings.ToLower(email)] = u.ID
	m.profiles[u.ID] = &Profile{
		UserID: u.ID, FullName: "", Birthdate: "", AvatarURL: "", AvatarMedia: "",
		AgeVerified: false,
	}

	return u, nil
}

func (m *Memory) UserByID(id string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[id]
	if !ok {
		return User{}, ErrNotFound
	}

	return u, nil
}

func (m *Memory) UserByEmail(email string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.byEmail[strings.ToLower(email)]
	if !ok {
		return User{}, ErrNotFound
	}

	return m.users[id], nil
}

func (m *Memory) SetUserRole(id string, role auth.UserRole) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	u.Role = role
	m.users[id] = u

	return u, nil
}

func (m *Memory) ListUsers(page, pageSize int) ([]User, int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	all := make([]User, 0, len(m.users))
	for _, u := range m.users {
		all = append(all, u)
	}
	slices.SortFunc(all, func(a, b User) int { return strings.Compare(a.Email, b.Email) })

	return paginate(all, page, pageSize), len(all)
}

func (m *Memory) ProfileOf(userID string) Profile {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if p, ok := m.profiles[userID]; ok {
		return *p
	}

	return Profile{
		UserID: userID, FullName: "", Birthdate: "", AvatarURL: "", AvatarMedia: "",
		AgeVerified: false,
	}
}

func (m *Memory) UpdateProfile(userID string, fn func(*Profile)) Profile {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[userID]
	if !ok {
		p = &Profile{
			UserID: userID, FullName: "", Birthdate: "", AvatarURL: "", AvatarMedia: "",
			AgeVerified: false,
		}
		m.profiles[userID] = p
	}
	fn(p)

	return *p
}

func (m *Memory) AddAddress(a Address) Address {
	m.mu.Lock()
	defer m.mu.Unlock()
	a.ID = uuid.NewString()
	m.addresses[a.UserID] = append(m.addresses[a.UserID], a)

	return a
}

func (m *Memory) DeleteAddress(userID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.addresses[userID]
	for i, a := range list {
		if a.ID == id {
			m.addresses[userID] = slices.Delete(list, i, i+1)

			return true
		}
	}

	return false
}

func (m *Memory) AddressesOf(userID string) []Address {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return slices.Clone(m.addresses[userID])
}

func (m *Memory) SeedProduct(p Product) Product {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.Currency == "" {
		p.Currency = defaultCurrency
	}
	p.CreatedAt = time.Now().UTC()
	cp := p
	m.products[cp.ID] = &cp
	m.skuIndex[cp.SKU] = cp.ID
	m.products_ = append(m.products_, cp.ID)
	m.ensureShopsLocked()
	m.ensureStockLocked(cp.ID)

	return cp
}

func (m *Memory) CreateProduct(p Product) (Product, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !p.ValidStrength() {
		return Product{}, ErrInvalidStrength
	}
	if _, dup := m.skuIndex[p.SKU]; dup {
		return Product{}, ErrConflict
	}
	p.ID = uuid.NewString()
	p.CreatedAt = time.Now().UTC()
	if p.Currency == "" {
		p.Currency = defaultCurrency
	}
	cp := p
	m.products[cp.ID] = &cp
	m.skuIndex[cp.SKU] = cp.ID
	m.products_ = append(m.products_, cp.ID)
	m.ensureShopsLocked()
	m.ensureStockLocked(cp.ID)

	return cp, nil
}

func (m *Memory) ProductByID(id string) (Product, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.products[id]
	if !ok {
		return Product{}, ErrNotFound
	}

	return *p, nil
}

func matchFilter(p Product, f ProductFilter) bool {
	if f.Kind != "" && !strings.EqualFold(p.Kind, f.Kind) {
		return false
	}
	if f.Brand != "" && !strings.EqualFold(p.Brand, f.Brand) {
		return false
	}
	if f.HasMin && p.PriceMinor < f.MinPrice {
		return false
	}
	if f.HasMax && p.PriceMinor > f.MaxPrice {
		return false
	}
	if f.MinAbv != 0 && p.AbvBp < f.MinAbv {
		return false
	}
	if f.MaxAbv != 0 && p.AbvBp > f.MaxAbv {
		return false
	}
	if f.MinVintage != 0 && p.VintageYear < f.MinVintage {
		return false
	}
	if f.MaxVintage != 0 && p.VintageYear > f.MaxVintage {
		return false
	}
	if f.Query != "" {
		hay := strings.ToLower(p.Name + " " + p.Description + " " + strings.Join(p.Tags, " "))
		if !strings.Contains(hay, strings.ToLower(f.Query)) {
			return false
		}
	}

	return true
}

func (m *Memory) ListProducts(f ProductFilter, page, pageSize int) ([]Product, int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Product
	for _, id := range m.products_ {
		if p, ok := m.products[id]; ok && matchFilter(*p, f) {
			out = append(out, *p)
		}
	}

	return paginate(out, page, pageSize), len(out)
}

func (m *Memory) UpdateProduct(id string, fn func(*Product)) (Product, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.products[id]
	if !ok {
		return Product{}, ErrNotFound
	}
	updated := *p
	fn(&updated)
	if !updated.ValidStrength() {
		return Product{}, ErrInvalidStrength
	}
	*p = updated

	return updated, nil
}

func (m *Memory) ReplaceCart(userID string, lines []CartLine) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var short []StockShortage
	for _, l := range lines {
		p, ok := m.products[l.ProductID]
		if !ok {
			return ErrNotFound
		}
		if l.Qty < 1 {
			return ErrConflict
		}
		if !p.InStock {
			short = append(short, StockShortage{
				ProductID: p.ID, Name: p.Name, Want: l.Qty, Have: 0,
			})

			continue
		}
		if shop := m.cartShops[userID]; shop != "" {
			m.ensureShopsLocked()
			m.ensureStockLocked(p.ID)
			if have := m.stock[stockKey{productID: p.ID, shopID: shop}]; l.Qty > have {
				short = append(short, StockShortage{
					ProductID: p.ID, Name: p.Name, Want: l.Qty, Have: have,
				})
			}
		}
	}
	if len(short) > 0 {
		return &InsufficientStockError{Items: short}
	}
	m.carts[userID] = slices.Clone(lines)

	return nil
}

func (m *Memory) CartOf(userID string) []CartLine {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return slices.Clone(m.carts[userID])
}

func (m *Memory) ClearCart(userID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.carts, userID)
}

// CartShopOf returns the cart's picked shop id ("" when none picked).
func (m *Memory) CartShopOf(userID string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.cartShops[userID]
}

// SetCartShop picks the shop for the cart; switching to a different shop
// wipes all lines (no carry-over).
func (m *Memory) SetCartShop(userID, shopID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if shopID != "" {
		m.ensureShopsLocked()
		if _, ok := m.shopIdx[shopID]; !ok {
			return ErrNotFound
		}
	}
	if m.cartShops[userID] != shopID {
		delete(m.carts, userID)
		m.cartShops[userID] = shopID
	}

	return nil
}

// SyncCart clamps over-qty lines to live shop stock and drops out-of-stock
// lines, persisting the result and reporting the before→after diff.
func (m *Memory) SyncCart(userID string) ([]CartLine, []CartLine, []CartSyncChange) {
	var (
		before  []CartLine
		after   []CartLine
		changes []CartSyncChange
	)

	m.mu.Lock()
	defer m.mu.Unlock()
	before = slices.Clone(m.carts[userID])
	shop := m.cartShops[userID]
	if shop == "" {
		return before, slices.Clone(before), nil
	}
	m.ensureShopsLocked()
	for _, l := range before {
		m.ensureStockLocked(l.ProductID)
		have := m.stock[stockKey{productID: l.ProductID, shopID: shop}]
		if p, ok := m.products[l.ProductID]; !ok || !p.InStock {
			have = 0
		}
		switch {
		case have <= 0:
			changes = append(
				changes,
				CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: 0},
			)
		case l.Qty > have:
			changes = append(
				changes,
				CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: have},
			)
			after = append(after, CartLine{ProductID: l.ProductID, Qty: have})
		default:
			after = append(after, l)
		}
	}
	if len(changes) > 0 {
		m.carts[userID] = slices.Clone(after)
	}

	return before, after, changes
}

// Slots is the delivery-slot vocabulary (EN DASH U+2013), in order.
//
//nolint:gochecknoglobals // This is a stub
var Slots = []string{"10:00–12:00", "12:00–14:00", "14:00–16:00", "16:00–18:00", "18:00–20:00"}

// SuggestSlot returns the next slot after busy, wrapping around.
func (m *Memory) SuggestSlot(busy string) string {
	for i, s := range Slots {
		if s == busy {
			return Slots[(i+1)%len(Slots)]
		}
	}

	return Slots[0]
}

// NotePaymentSucceeded clears the buyer's cart after first successful payment.
func (m *Memory) NotePaymentSucceeded(orderID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[orderID]
	if !ok {
		return
	}
	delete(m.carts, o.UserID)
}

// DeleteUser hard-deletes account rows; orders/payments/feedback survive.
func (m *Memory) DeleteUser(userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[userID]; !ok {
		return ErrNotFound
	}
	for email, id := range m.byEmail {
		if id == userID {
			delete(m.byEmail, email)

			break
		}
	}
	delete(m.users, userID)
	delete(m.profiles, userID)
	delete(m.addresses, userID)
	delete(m.carts, userID)
	delete(m.cartShops, userID)

	return nil
}

func (m *Memory) CreateOrderFromCart(userID, slot string) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, err := m.createOrderLocked(userID, m.carts[userID], "", slot, nil)
	if err != nil {
		return Order{}, err
	}
	raw, err := outboxEventPayload(o.ID, events.EventOrderCreated, map[string]string{
		"total_minor": strconv.FormatInt(o.TotalMinor, 10),
		"shop_id":     o.ShopID,
		"slot":        o.Slot,
	})
	if err != nil {
		return Order{}, err
	}
	m.appendOutbox(o.ID, events.EventOrderCreated, raw)

	return o, nil
}

// RecreateOrder builds a fresh order from the current cart minus the dead
// lines of an unpayable order; the conflicted order stays unpayable.
func (m *Memory) RecreateOrder(userID, orderID, slot string) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[orderID]
	if !ok || o.UserID != userID {
		return Order{}, ErrNotFound
	}
	if o.Status != orderStatusUnpayable {
		return Order{}, ErrConflict
	}
	// The fresh order rebuilds at the original order's shop: a cart picked
	// to another shop would mix shops, so reject and name the conflict
	// instead of silently re-pointing the cart.
	if cs := m.cartShops[userID]; cs != "" && cs != o.ShopID {
		return Order{}, fmt.Errorf(
			"%w: cart picked to shop %s, order is at shop %s",
			ErrShopConflict,
			cs,
			o.ShopID,
		)
	}
	m.ensureShopsLocked()
	dead := map[string]bool{}
	for _, it := range o.Items {
		m.ensureStockLocked(it.ProductID)
		if m.stock[stockKey{productID: it.ProductID, shopID: o.ShopID}] < it.Qty {
			dead[it.ProductID] = true
		}
	}
	if slot == "" {
		slot = o.Slot
	}
	nu, err := m.createOrderLocked(userID, m.carts[userID], "", slot, dead)
	if err != nil {
		return Order{}, err
	}
	raw, err := outboxEventPayload(nu.ID, events.EventOrderCreated, map[string]string{
		"total_minor":   strconv.FormatInt(nu.TotalMinor, 10),
		"shop_id":       nu.ShopID,
		"slot":          nu.Slot,
		"prev_order_id": orderID,
	})
	if err != nil {
		return Order{}, err
	}
	m.appendOutbox(nu.ID, events.EventOrderCreated, raw)

	return nu, nil
}

func (m *Memory) OrdersOf(userID string) []Order {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Order
	for _, id := range m.order {
		if o := m.orders[id]; o != nil && o.UserID == userID {
			out = append(out, *o)
		}
	}

	return out
}

func (m *Memory) OrderByID(id string) (Order, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	o, ok := m.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}

	return *o, nil
}

func (m *Memory) SetOrderStatus(id, status string) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	if !validAdminOrderTransition(o.Status, status) {
		return Order{}, ErrConflict
	}
	paymentID, exists := m.payByOrd[id]
	if !exists || m.payments[paymentID].Status != paymentStatusSucceeded {
		return Order{}, ErrConflict
	}
	o.Status = status

	return *o, nil
}

func (m *Memory) CancelOrder(userID, id string) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	if o.UserID != userID {
		return Order{}, ErrNotFound
	}
	switch o.Status {
	case orderStatusCancelled:
		return *o, nil
	case orderStatusPaid, orderStatusDelivering, orderStatusDelivered:
		return Order{}, ErrConflict
	}
	o.Status = orderStatusCancelled
	raw, err := outboxEventPayload(id, events.EventOrderCancelled, nil)
	if err != nil {
		return Order{}, err
	}
	m.appendOutbox(id, events.EventOrderCancelled, raw)

	return *o, nil
}

func (m *Memory) CreatePayment(
	orderID string,
	amount int64,
	currency, provider string,
) (Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.orders[orderID]
	if !ok {
		return Payment{}, ErrNotFound
	}
	// A conflicted order stays unpayable: no charge for a failed attempt.
	if o.Status == orderStatusUnpayable {
		return Payment{}, ErrUnpayable
	}
	if id, dup := m.payByOrd[orderID]; dup {
		return *m.payments[id], nil
	}
	p := Payment{
		ID: uuid.NewString(), OrderID: orderID, Provider: provider,
		Status: paymentStatusPending, AmountMinor: amount, Currency: currency,
		ProviderPayment: "", IdempotencyKey: uuid.NewString(), CreatedAt: time.Now().UTC(),
	}
	m.payments[p.ID] = &p
	m.payByOrd[orderID] = p.ID
	if o.Status == orderStatusCreated {
		o.Status = orderStatusPaymentPending
	}

	return p, nil
}

func (m *Memory) PaymentByID(id string) (Payment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.payments[id]
	if !ok {
		return Payment{}, ErrNotFound
	}

	return *p, nil
}

func (m *Memory) PaymentByOrder(orderID string) (Payment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.payByOrd[orderID]
	if !ok {
		return Payment{}, ErrNotFound
	}

	return *m.payments[id], nil
}

func (m *Memory) MarkPaymentSucceeded(paymentID, providerPayment string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.payments[paymentID]
	if !ok {
		return ErrNotFound
	}
	if p.Status == paymentStatusSucceeded {
		return nil // idempotent: stock was decremented on first success
	}
	if p.Status != paymentStatusPending {
		return ErrConflict
	}
	o := m.orders[p.OrderID]
	if o != nil && o.Status == orderStatusCancelled {
		return ErrConflict
	}
	// A conflicted order stays unpayable: retries are refused even if stock
	// recovered, only RecreateOrder spins a fresh order off the cart.
	if o != nil && o.Status == orderStatusUnpayable {
		return &InsufficientStockError{Items: m.deadLinesLocked(o)}
	}
	if o != nil && o.ShopID != "" {
		// Verify every line before touching anything: all-or-nothing.
		// A shortfall marks the order unpayable and names the dead lines;
		// the payment stays pending so no money moves.
		if short := m.deadLinesLocked(o); len(short) > 0 {
			o.Status = orderStatusUnpayable

			return &InsufficientStockError{Items: short}
		}
		for _, it := range o.Items {
			k := stockKey{productID: it.ProductID, shopID: o.ShopID}
			m.stock[k] -= it.Qty
		}
	}
	p.Status = paymentStatusSucceeded
	p.ProviderPayment = providerPayment
	var totalMinor int64
	if o != nil {
		o.Status = orderStatusPaid
		totalMinor = o.TotalMinor
	}
	raw, err := outboxEventPayload(p.OrderID, events.EventOrderPaid, map[string]string{
		"total_minor": strconv.FormatInt(totalMinor, 10),
		"payment_id":  paymentID,
		"provider":    p.Provider,
	})
	if err != nil {
		return err
	}
	m.appendOutbox(p.OrderID, events.EventOrderPaid, raw)

	return nil
}

func (m *Memory) MarkPaymentRefunded(paymentID string, amountMinor int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.payments[paymentID]
	if !ok {
		return ErrNotFound
	}
	if p.Status != paymentStatusSucceeded {
		return ErrConflict
	}
	if amountMinor <= 0 || amountMinor >= p.AmountMinor {
		p.Status = paymentStatusRefunded

		return nil
	}
	p.Status = paymentStatusPartiallyRefunded

	return nil
}

func (m *Memory) CreateUpload(u Upload) Upload {
	m.mu.Lock()
	defer m.mu.Unlock()
	u.ID = uuid.NewString()
	u.CreatedAt = time.Now().UTC()
	if u.Status == "" {
		u.Status = uploadStatusPending
	}
	cp := u
	m.uploads[cp.ID] = &cp

	return cp
}

func (m *Memory) UploadByID(id string) (Upload, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.uploads[id]
	if !ok {
		return Upload{}, ErrNotFound
	}

	return *u, nil
}

func (m *Memory) ConfirmUpload(id string) (Upload, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.uploads[id]
	if !ok {
		return Upload{}, ErrNotFound
	}
	if len(m.blobs[id]) == 0 {
		return Upload{}, ErrConflict
	}
	u.Status = "confirmed"

	return *u, nil
}

func (m *Memory) DeleteUpload(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.uploads[id]; !ok {
		return false
	}
	delete(m.uploads, id)
	delete(m.blobs, id)

	return true
}

func (m *Memory) PutUploadBlob(id string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.uploads[id]; !ok {
		return ErrNotFound
	}
	m.blobs[id] = append([]byte(nil), data...)

	return nil
}

func (m *Memory) UploadBlob(id string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.uploads[id]; !ok {
		return nil, ErrNotFound
	}
	b, ok := m.blobs[id]
	if !ok {
		return nil, ErrNotFound
	}

	return append([]byte(nil), b...), nil
}

func (m *Memory) MarkUserAgeVerified(userID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.profiles[userID]; ok {
		p.AgeVerified = true
	} else {
		m.profiles[userID] = &Profile{
			UserID: userID, FullName: "", Birthdate: "", AvatarURL: "", AvatarMedia: "",
			AgeVerified: true,
		}
	}
}

func (m *Memory) SeedAdmin(email, hash string) User {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.byEmail[strings.ToLower(email)]; ok {
		return m.users[id]
	}
	u := User{
		ID:           uuid.NewString(),
		Email:        email,
		PasswordHash: hash,
		Role:         auth.AdminRole,
		CreatedAt:    time.Now().UTC(),
	}
	m.users[u.ID] = u
	m.byEmail[strings.ToLower(email)] = u.ID
	m.profiles[u.ID] = &Profile{
		UserID: u.ID, FullName: "", Birthdate: "", AvatarURL: "", AvatarMedia: "",
		AgeVerified: false,
	}

	return u
}

func (m *Memory) ListOccasions() []Occasion {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return slices.Clone(m.occasions)
}

func (m *Memory) RecordFeedback(f Feedback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.feedback = append(m.feedback, f)
}

// Feedbacks returns a copy of all recorded feedback (test observability).
func (m *Memory) Feedbacks() []Feedback {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return slices.Clone(m.feedback)
}

// ClaimOutboxBatch returns up to limit unpublished rows in ID order.
func (m *Memory) ClaimOutboxBatch(_ context.Context, limit int) ([]events.OutboxRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []events.OutboxRecord
	for _, rec := range m.outbox {
		if m.outboxPub[rec.ID] {
			continue
		}
		out = append(out, rec)
		if len(out) >= limit {
			break
		}
	}

	return out, nil
}

// MarkOutboxPublished flags the given IDs as published; empty ids is a no-op.
func (m *Memory) MarkOutboxPublished(_ context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range ids {
		m.outboxPub[id] = true
	}

	return nil
}

// createOrderLocked snapshots explicit lines at the cart's picked shop. Dead
// product ids (lost-race leftovers) are dropped up front; out-of-stock lines
// are silently dropped, then an emptied cart → ErrEmptyCart and remaining
// shortfalls → *InsufficientStockError. Nothing is written on refusal.
// Caller must hold m.mu.
func (m *Memory) createOrderLocked(
	userID string,
	lines []CartLine,
	orderID, slot string,
	dead map[string]bool,
) (Order, error) {
	shopID, shop, err := m.resolveOrderShopLocked(userID)
	if err != nil {
		return Order{}, err
	}
	kept := m.dropDeadLinesLocked(lines, shopID, dead)
	if len(kept) == 0 {
		return Order{}, ErrEmptyCart
	}
	if m.slotBusyLocked(slot, shopID) {
		return Order{}, ErrSlotBusy
	}
	short, err := m.collectLockedShortages(kept, shopID)
	if err != nil {
		return Order{}, err
	}
	if len(short) > 0 {
		return Order{}, &InsufficientStockError{Items: short}
	}
	o := m.assembleLockedOrder(userID, orderID, slot, shopID, shop, kept)
	cp := o
	m.orders[cp.ID] = &cp
	m.order = append(m.order, cp.ID)

	return cp, nil
}

// resolveOrderShopLocked maps the cart's picked shop to its row index.
func (m *Memory) resolveOrderShopLocked(userID string) (string, int, error) {
	shopID := m.cartShops[userID]
	if shopID == "" {
		return "", 0, ErrNoShop
	}
	m.ensureShopsLocked()
	shop, ok := m.shopIdx[shopID]
	if !ok {
		return "", 0, ErrNoShop
	}

	return shopID, shop, nil
}

// dropDeadLinesLocked removes lost-race and out-of-stock lines.
func (m *Memory) dropDeadLinesLocked(
	lines []CartLine,
	shopID string,
	dead map[string]bool,
) []CartLine {
	var kept []CartLine
	for _, l := range lines {
		if dead[l.ProductID] {
			continue
		}
		m.ensureStockLocked(l.ProductID)
		if p, ok := m.products[l.ProductID]; !ok || !p.InStock {
			continue
		}
		if m.stock[stockKey{productID: l.ProductID, shopID: shopID}] <= 0 {
			continue
		}
		kept = append(kept, l)
	}

	return kept
}

// slotBusyLocked reports whether the pickup window is taken at the same shop.
// Unpayable orders are dead: they hold no stock and no slot.
func (m *Memory) slotBusyLocked(slot, shopID string) bool {
	if slot == "" {
		return false
	}
	for _, o := range m.orders {
		// Pickup windows are per-shop capacity (each shop fulfills
		// its own orders), so only the same shop blocks the slot.
		if o.Slot == slot && o.ShopID == shopID && o.Status != orderStatusCancelled &&
			o.Status != orderStatusDelivered &&
			o.Status != orderStatusUnpayable {
			return true
		}
	}

	return false
}

// collectLockedShortages names the kept lines exceeding live shop stock.
func (m *Memory) collectLockedShortages(kept []CartLine, shopID string) ([]StockShortage, error) {
	var short []StockShortage
	for _, l := range kept {
		p, ok := m.products[l.ProductID]
		if !ok {
			// No product-delete endpoint exists, so this fires only for
			// ghost rows; Postgres diverges here (its JOIN silently drops
			// such lines, see createOrderTx), kept in sync by convention.
			return nil, ErrNotFound
		}
		if have := m.stock[stockKey{productID: l.ProductID, shopID: shopID}]; l.Qty > have {
			short = append(
				short,
				StockShortage{ProductID: p.ID, Name: p.Name, Want: l.Qty, Have: have},
			)
		}
	}

	return short, nil
}

// assembleLockedOrder totals the kept lines into a created order.
func (m *Memory) assembleLockedOrder(
	userID, orderID, slot, shopID string,
	shop int,
	kept []CartLine,
) Order {
	shopRow := m.shops[shop]
	o := Order{
		ID:          orderID,
		UserID:      userID,
		Status:      orderStatusCreated,
		ShopID:      shopID,
		Items:       nil,
		TotalMinor:  0,
		AddressLine: shopRow.AddressLine,
		Slot:        slot,
		Currency:    defaultCurrency,
		CreatedAt:   time.Now().UTC(),
	}
	if o.ID == "" {
		o.ID = uuid.NewString()
	}
	for _, l := range kept {
		p := m.products[l.ProductID]
		o.Items = append(
			o.Items,
			OrderItem{ProductID: p.ID, Name: p.Name, Qty: l.Qty, PriceMinor: p.PriceMinor},
		)
		o.TotalMinor += int64(l.Qty) * p.PriceMinor
		if o.Currency == "" {
			o.Currency = p.Currency
		}
	}

	return o
}

// deadLinesLocked names the order's lines the shop cannot fulfill right
// now. Caller must hold m.mu.
func (m *Memory) deadLinesLocked(o *Order) []StockShortage {
	var short []StockShortage
	for _, it := range o.Items {
		m.ensureStockLocked(it.ProductID)
		have := m.stock[stockKey{productID: it.ProductID, shopID: o.ShopID}]
		if p, ok := m.products[it.ProductID]; !ok || !p.InStock {
			have = 0
		}
		if have < it.Qty {
			short = append(
				short,
				StockShortage{ProductID: it.ProductID, Name: it.Name, Want: it.Qty, Have: have},
			)
		}
	}

	return short
}

func paginate[T any](all []T, page, pageSize int) []T {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= len(all) {
		return []T{}
	}
	end := min(start+pageSize, len(all))

	return all[start:end]
}

// appendOutbox queues one unpublished event; the caller must hold m.mu.
// IDs start at 1 in claim order.
func (m *Memory) appendOutbox(orderID, event string, payload []byte) {
	m.nextOutboxID++
	m.outbox = append(m.outbox, events.OutboxRecord{
		ID:        m.nextOutboxID,
		OrderID:   orderID,
		Event:     event,
		Payload:   payload,
		CreatedAt: time.Now().UTC(),
	})
}
