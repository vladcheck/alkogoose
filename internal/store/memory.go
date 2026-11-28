package store

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Memory is a mutex-guarded in-memory Store implementation.
type Memory struct {
	mu        sync.RWMutex
	users     map[string]User
	byEmail   map[string]string
	profiles  map[string]*Profile
	addresses map[string][]Address
	products  map[string]*Product
	skuIndex  map[string]string
	order     []string
	products_ []string
	carts     map[string][]CartLine
	orders    map[string]*Order
	payments  map[string]*Payment
	payByOrd  map[string]string
	uploads   map[string]*Upload
	blobs     map[string][]byte
	occasions []Occasion
	feedback  []Feedback
	shops     []Shop
	shopIdx   map[string]int
	stock     map[stockKey]int
}

// NewMemory builds an empty Memory store.
func NewMemory() *Memory {
	return &Memory{
		users:     make(map[string]User),
		byEmail:   make(map[string]string),
		profiles:  make(map[string]*Profile),
		addresses: make(map[string][]Address),
		products:  make(map[string]*Product),
		skuIndex:  make(map[string]string),
		carts:     make(map[string][]CartLine),
		orders:    make(map[string]*Order),
		payments:  make(map[string]*Payment),
		payByOrd:  make(map[string]string),
		uploads:   make(map[string]*Upload),
		blobs:     make(map[string][]byte),
		shopIdx:   make(map[string]int),
		stock:     make(map[stockKey]int),
		occasions: []Occasion{
			{Slug: "date", Title: "Romantic date"},
			{Slug: "party", Title: "Party with friends"},
			{Slug: "gift", Title: "Gift"},
		},
	}
}

func (m *Memory) CreateUser(email, hash, role string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, dup := m.byEmail[strings.ToLower(email)]; dup {
		return User{}, ErrConflict
	}
	u := User{ID: uuid.NewString(), Email: email, PasswordHash: hash, Role: role, CreatedAt: time.Now().UTC()}
	m.users[u.ID] = u
	m.byEmail[strings.ToLower(email)] = u.ID
	m.profiles[u.ID] = &Profile{UserID: u.ID}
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

func (m *Memory) SetUserRole(id, role string) (User, error) {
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
	return Profile{UserID: userID}
}

func (m *Memory) UpdateProfile(userID string, fn func(*Profile)) Profile {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[userID]
	if !ok {
		p = &Profile{UserID: userID}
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
		p.Currency = "RUB"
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
	if _, dup := m.skuIndex[p.SKU]; dup {
		return Product{}, ErrConflict
	}
	p.ID = uuid.NewString()
	p.CreatedAt = time.Now().UTC()
	if p.Currency == "" {
		p.Currency = "RUB"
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
	fn(p)
	return *p, nil
}

func (m *Memory) ReplaceCart(userID string, lines []CartLine) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range lines {
		if _, ok := m.products[l.ProductID]; !ok {
			return ErrNotFound
		}
		if l.Qty < 1 {
			return ErrConflict
		}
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

// Slots is the delivery-slot vocabulary (EN DASH U+2013), in order.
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
	return nil
}

func (m *Memory) CreateOrderFromCart(userID, addrLine, slot string) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	lines := m.carts[userID]
	if len(lines) == 0 {
		return Order{}, ErrEmptyCart
	}
	if slot != "" {
		for _, o := range m.orders {
			if o.Slot == slot && o.Status != "cancelled" && o.Status != "delivered" {
				return Order{}, ErrSlotBusy
			}
		}
	}
	m.ensureShopsLocked()
	o := Order{
		ID: uuid.NewString(), UserID: userID, Status: "created",
		AddressLine: addrLine, Slot: slot, Currency: "RUB", CreatedAt: time.Now().UTC(),
	}
	for _, l := range lines {
		p, ok := m.products[l.ProductID]
		if !ok {
			return Order{}, ErrNotFound
		}
		m.ensureStockLocked(p.ID)
		o.Items = append(o.Items, OrderItem{ProductID: p.ID, Name: p.Name, Qty: l.Qty, PriceMinor: p.PriceMinor})
		o.TotalMinor += int64(l.Qty) * p.PriceMinor
		if o.Currency == "" {
			o.Currency = p.Currency
		}
	}
	// Assign the first shop (fixed order) that can fully fulfill the cart;
	// creation never fails on stock, so fall back to shop 1 and let payment
	// enforce.
	if len(m.shops) > 0 {
		o.ShopID = m.shops[0].ID
	outer:
		for _, s := range m.shops {
			for _, it := range o.Items {
				if m.stock[stockKey{productID: it.ProductID, shopID: s.ID}] < it.Qty {
					continue outer
				}
			}
			o.ShopID = s.ID
			break
		}
	}
	cp := o
	m.orders[cp.ID] = &cp
	m.order = append(m.order, cp.ID)
	return cp, nil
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
	case "paid", "delivering", "delivered":
		return Order{}, ErrConflict
	}
	o.Status = "cancelled"
	return *o, nil
}

func (m *Memory) CreatePayment(orderID string, amount int64, currency, provider string) (Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.orders[orderID]; !ok {
		return Payment{}, ErrNotFound
	}
	if id, dup := m.payByOrd[orderID]; dup {
		return *m.payments[id], nil
	}
	p := Payment{
		ID: uuid.NewString(), OrderID: orderID, Provider: provider,
		Status: "pending", AmountMinor: amount, Currency: currency,
		IdempotencyKey: uuid.NewString(), CreatedAt: time.Now().UTC(),
	}
	m.payments[p.ID] = &p
	m.payByOrd[orderID] = p.ID
	if o := m.orders[orderID]; o.Status == "created" {
		o.Status = "payment_pending"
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
	if p.Status == "succeeded" {
		return nil // idempotent: stock was decremented on first success
	}
	o := m.orders[p.OrderID]
	if o != nil && o.ShopID != "" {
		// Verify every line before touching anything: all-or-nothing.
		for _, it := range o.Items {
			if m.stock[stockKey{productID: it.ProductID, shopID: o.ShopID}] < it.Qty {
				return ErrInsufficientStock
			}
		}
		for _, it := range o.Items {
			k := stockKey{productID: it.ProductID, shopID: o.ShopID}
			m.stock[k] -= it.Qty
		}
	}
	p.Status = "succeeded"
	p.ProviderPayment = providerPayment
	if o != nil {
		o.Status = "paid"
	}
	return nil
}

func (m *Memory) MarkPaymentRefunded(paymentID string, amountMinor int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.payments[paymentID]
	if !ok {
		return ErrNotFound
	}
	if p.Status == "refunded" || p.Status == "partially_refunded" {
		return ErrConflict
	}
	if amountMinor <= 0 || amountMinor >= p.AmountMinor {
		p.Status = "refunded"
		return nil
	}
	p.Status = "partially_refunded"
	return nil
}

func (m *Memory) CreateUpload(u Upload) Upload {
	m.mu.Lock()
	defer m.mu.Unlock()
	u.ID = uuid.NewString()
	u.CreatedAt = time.Now().UTC()
	if u.Status == "" {
		u.Status = "pending"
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
		m.profiles[userID] = &Profile{UserID: userID, AgeVerified: true}
	}
}

func (m *Memory) SeedAdmin(email, hash string) User {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.byEmail[strings.ToLower(email)]; ok {
		return m.users[id]
	}
	u := User{ID: uuid.NewString(), Email: email, PasswordHash: hash, Role: "admin", CreatedAt: time.Now().UTC()}
	m.users[u.ID] = u
	m.byEmail[strings.ToLower(email)] = u.ID
	m.profiles[u.ID] = &Profile{UserID: u.ID}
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
