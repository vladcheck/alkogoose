package store

import (
	"errors"
	"testing"
)

//nolint:exhaustruct,noinlineerr // Focused fixtures and concise assertions.
func TestAdminOrderLifecycleAndRefundReplay(t *testing.T) {
	t.Parallel()
	m := NewMemory()
	var product Product
	product.SKU, product.Name, product.Kind = "order-test", "Test", "wine"
	product.PriceMinor, product.Currency, product.InStock = 100, "RUB", true
	p := m.SeedProduct(product)
	m.SeedShops()
	shop := m.ListShops()[0].ID
	if err := m.SetCartShop("buyer", shop); err != nil {
		t.Fatal(err)
	}
	if err := m.ReplaceCart("buyer", []CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	order, err := m.CreateOrderFromCart("buyer", "10:00–12:00")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"paid", "delivering", "delivered"} {
		if _, err = m.SetOrderStatus(order.ID, status); !errors.Is(err, ErrConflict) {
			t.Fatalf("unpaid %s: %v", status, err)
		}
	}
	pay, err := m.CreatePayment(order.ID, 100, "RUB", "stub")
	if err != nil {
		t.Fatal(err)
	}
	before := m.StockOf(p.ID, shop)
	if err = m.MarkPaymentSucceeded(pay.ID, "success"); err != nil {
		t.Fatal(err)
	}
	if _, err = m.SetOrderStatus(order.ID, "delivered"); !errors.Is(err, ErrConflict) {
		t.Fatalf("skip delivering: %v", err)
	}
	for _, status := range []string{"delivering", "delivering", "delivered", "delivered"} {
		if _, err = m.SetOrderStatus(order.ID, status); err != nil {
			t.Fatalf("%s: %v", status, err)
		}
	}
	list, total, err := m.ListOrders(
		OrderFilter{ShopID: shop, Slot: "10:00", Status: "delivered", Query: order.ID[:8]},
		1,
		20,
	)
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("list: %v %d %v", list, total, err)
	}
	if err = m.MarkPaymentRefunded(pay.ID, 0); err != nil {
		t.Fatal(err)
	}
	if err = m.MarkPaymentSucceeded(pay.ID, "replay"); !errors.Is(err, ErrConflict) {
		t.Fatalf("refunded replay: %v", err)
	}
	if got := m.StockOf(p.ID, shop); got != before-1 {
		t.Fatalf("stock: got %d want %d", got, before-1)
	}
}

//nolint:exhaustruct,noinlineerr // Focused fixtures and concise assertions.
func TestInactiveProductCannotBePaid(t *testing.T) {
	t.Parallel()
	m := NewMemory()
	var product Product
	product.SKU, product.Name, product.Kind = "inactive-test", "Test", "wine"
	product.PriceMinor, product.InStock = 100, true
	p := m.SeedProduct(product)
	m.SeedShops()
	shop := m.ListShops()[0].ID
	if err := m.SetCartShop("buyer", shop); err != nil {
		t.Fatal(err)
	}
	if err := m.ReplaceCart("buyer", []CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	order, err := m.CreateOrderFromCart("buyer", "")
	if err != nil {
		t.Fatal(err)
	}
	pay, err := m.CreatePayment(order.ID, 100, "RUB", "stub")
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.UpdateProduct(p.ID, func(p *Product) { p.InStock = false })
	if err != nil {
		t.Fatal(err)
	}
	before := m.StockOf(p.ID, shop)
	if err = m.MarkPaymentSucceeded(pay.ID, "x"); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("inactive payment: %v", err)
	}
	if m.StockOf(p.ID, shop) != before {
		t.Fatal("stock changed")
	}
}
