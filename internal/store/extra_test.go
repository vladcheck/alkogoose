package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestMemoryUsersProfilesAddresses(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	u, _ := s.CreateUser("z@b.c", "h", auth.BuyerRole)
	_, err := s.CreateUser("a@b.c", "h", auth.BuyerRole)
	if err != nil {
		t.Fatal(err)
	}
	users, total := s.ListUsers(1, 20)
	if total != 2 || len(users) != 2 {
		t.Fatalf("total=%d", total)
	}
	if users[0].Email != "a@b.c" {
		t.Fatalf("not sorted: %q", users[0].Email)
	}
	if _, total := s.ListUsers(9, 20); total != 2 {
		t.Fatalf("total=%d", total)
	}
	upd, err := s.SetUserRole(u.ID, auth.AdminRole)
	if err != nil || upd.Role != auth.AdminRole {
		t.Fatalf("SetUserRole: %+v %v", upd, err)
	}
	_, err = s.SetUserRole("nope", auth.AdminRole)
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.UserByEmail("nope@x")
	if err == nil {
		t.Fatal("expected not-found")
	}
	p := s.UpdateProfile(u.ID, func(pp *store.Profile) { pp.FullName = "Zed" })
	if p.FullName != "Zed" {
		t.Fatal("profile not updated")
	}
	p2 := s.ProfileOf("ghost")
	if p2.UserID != "ghost" {
		t.Fatal("ghost profile mismatch")
	}
	s.MarkUserAgeVerified("ghost")
	if !s.ProfileOf("ghost").AgeVerified {
		t.Fatal("ghost age not verified")
	}
	s.MarkUserAgeVerified(u.ID)
	a1 := s.AddAddress(store.Address{
		ID: "", UserID: u.ID, Label: "h", Line: "L1", City: "", Postal: "", IsDefault: false,
	})
	a2 := s.AddAddress(store.Address{
		ID: "", UserID: u.ID, Label: "w", Line: "L2", City: "", Postal: "", IsDefault: false,
	})
	if len(s.AddressesOf(u.ID)) != 2 {
		t.Fatal("expected 2 addresses")
	}
	if !s.DeleteAddress(u.ID, a1.ID) {
		t.Fatal("delete failed")
	}
	if s.DeleteAddress(u.ID, "nope") {
		t.Fatal("delete of missing must be false")
	}
	if s.DeleteAddress("other", a2.ID) {
		t.Fatal("delete of other user must be false")
	}
	if len(s.AddressesOf(u.ID)) != 1 {
		t.Fatal("expected 1 address left")
	}
}

func TestMemoryProductsFilters(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p1 := s.SeedProduct(
		store.Product{
			ID: "", SKU: "A", Name: "X", Description: "", Kind: "wine", Brand: "B1",
			AbvBp: 1000, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "", Tags: nil, PhotoURLs: nil, InStock: false, CreatedAt: time.Time{},
		},
	)
	_ = p1
	s.SeedProduct(
		store.Product{
			ID: "", SKU: "B", Name: "Y", Description: "", Kind: "beer", Brand: "B1",
			AbvBp: 500, VolumeMl: 0, VintageYear: 0, PriceMinor: 500,
			Currency: "", Tags: nil, PhotoURLs: nil, InStock: false, CreatedAt: time.Time{},
		},
	)
	_, err := s.CreateProduct(store.Product{
		ID: "", SKU: "A", Name: "", Description: "", Kind: "", Brand: "",
		AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 0,
		Currency: "", Tags: nil, PhotoURLs: nil, InStock: false, CreatedAt: time.Time{},
	})
	if err == nil {
		t.Fatal("dup sku must fail")
	}
	_, err = s.ProductByID("nope")
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.UpdateProduct("nope", func(*store.Product) {})
	if err == nil {
		t.Fatal("expected not-found")
	}
	upd, err := s.UpdateProduct(p1.ID, func(p *store.Product) { p.Name = "X2" })
	if err != nil || upd.Name != "X2" {
		t.Fatalf("update: %+v %v", upd, err)
	}
	//nolint:dupl
	cases := []struct {
		name string
		f    store.ProductFilter
		want int
	}{
		{"kind", store.ProductFilter{
			Kind: "WINE", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 1},
		{"brand", store.ProductFilter{
			Kind: "", Brand: "b1", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 2},
		{"minprice", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 400, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: true, HasMax: false,
		}, 1},
		{"maxprice", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 200, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: true,
		}, 1},
		{"minabv", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 900, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 1},
		{"maxabv", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 600,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 1},
		{"query", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "y", HasMin: false, HasMax: false,
		}, 1},
	}
	for _, c := range cases {
		items, total := s.ListProducts(c.f, 1, 20)
		if total != c.want || len(items) != c.want {
			t.Fatalf("%s: got %d/%d want %d", c.name, len(items), total, c.want)
		}
	}
	if items, _ := s.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 9, 20); len(items) != 0 {
		t.Fatal("page overflow must be empty")
	}
	if items, _ := s.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 0, 0); len(items) != 2 {
		t.Fatalf("zero page defaults: %d", len(items))
	}
}

func TestMemoryCartErrors(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(store.Product{
		ID: "", SKU: "C", Name: "C", Description: "", Kind: "wine", Brand: "",
		AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 10,
		Currency: "", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	})
	mustPickShop(t, s, "u")
	err := s.ReplaceCart("u", []store.CartLine{{ProductID: "nope", Qty: 1}})
	if err == nil {
		t.Fatal("unknown product must fail")
	}
	err = s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 0}})
	if err == nil {
		t.Fatal("qty 0 must fail")
	}
	_, err = s.CreateOrderFromCart("u", "s")
	if err == nil {
		t.Fatal("empty cart must fail")
	}
	_ = s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	_, err = s.CreatePayment("nope", 1, "RUB", "x")
	if err == nil {
		t.Fatal("payment for missing order must fail")
	}
	o, _ := s.CreateOrderFromCart("u", "s")
	pay, _ := s.CreatePayment(o.ID, 10, "RUB", "stub")
	pay2, _ := s.CreatePayment(o.ID, 10, "RUB", "stub")
	if pay.ID != pay2.ID {
		t.Fatal("duplicate payment must be idempotent")
	}
	err = s.MarkPaymentSucceeded("nope", "x")
	if err == nil {
		t.Fatal("expected not-found")
	}
	err = s.MarkPaymentRefunded("nope", 0)
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.PaymentByID("nope")
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.PaymentByOrder("nope")
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.OrderByID("nope")
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.SetOrderStatus("nope", "paid")
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.CancelOrder("u", "nope")
	if err == nil {
		t.Fatal("expected not-found")
	}
	_ = s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	o2, _ := s.CreateOrderFromCart("u", "s")
	_, err = s.CancelOrder("other", o2.ID)
	if err == nil {
		t.Fatal("other user cancel must fail")
	}
	err = s.MarkPaymentSucceeded(pay.ID, "success")
	if err != nil {
		t.Fatal(err)
	}
	err = s.MarkPaymentRefunded(pay.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.PaymentByID(pay.ID)
	if got.Status != "refunded" {
		t.Fatalf("status=%q", got.Status)
	}
	err = s.MarkPaymentRefunded(pay.ID, 5)
	if err == nil {
		t.Fatal("second refund must fail")
	}
	_ = s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	o3, _ := s.CreateOrderFromCart("u", "s3")
	pay3, _ := s.CreatePayment(o3.ID, 100, "RUB", "stub")
	err = s.MarkPaymentSucceeded(pay3.ID, "success")
	if err != nil {
		t.Fatal(err)
	}
	err = s.MarkPaymentRefunded(pay3.ID, 40)
	if err != nil {
		t.Fatal(err)
	}
	got3, _ := s.PaymentByID(pay3.ID)
	if got3.Status != "partially_refunded" {
		t.Fatalf("status=%q", got3.Status)
	}
	_ = s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	o4, _ := s.CreateOrderFromCart("u", "s4")
	pay4, _ := s.CreatePayment(o4.ID, 100, "RUB", "stub")
	err = s.MarkPaymentSucceeded(pay4.ID, "success")
	if err != nil {
		t.Fatal(err)
	}
	err = s.MarkPaymentRefunded(pay4.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	got4, _ := s.PaymentByID(pay4.ID)
	if got4.Status != "refunded" {
		t.Fatalf("status=%q", got4.Status)
	}
	if len(s.OrdersOf("nobody")) != 0 {
		t.Fatal("expected no orders")
	}
}

func TestMemoryUploadsOccasions(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	up := s.CreateUpload(
		store.Upload{
			ID:          "",
			OwnerUserID: "u",
			ObjectKey:   "k",
			ContentType: "image/png",
			SizeBytes:   5,
			Status:      "",
			CreatedAt:   time.Time{},
		},
	)
	if up.Status != "pending" {
		t.Fatalf("status=%q", up.Status)
	}
	_, err := s.UploadByID("nope")
	if err == nil {
		t.Fatal("expected not-found")
	}
	_, err = s.ConfirmUpload(up.ID)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("confirm without bytes: %+v %v, want ErrConflict", up, err)
	}
	err = s.PutUploadBlob(up.ID, []byte{1, 2, 3, 4, 5})
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.ConfirmUpload(up.ID)
	if err != nil || c.Status != "confirmed" {
		t.Fatalf("confirm: %+v %v", c, err)
	}
	_, err = s.ConfirmUpload("nope")
	if err == nil {
		t.Fatal("expected not-found")
	}
	if !s.DeleteUpload(up.ID) || s.DeleteUpload(up.ID) {
		t.Fatal("delete semantics wrong")
	}
	if len(s.ListOccasions()) != 3 {
		t.Fatal("expected 3 occasions")
	}
	s.RecordFeedback(store.Feedback{RequestID: "r", ProductID: "p", Rating: 5, UserID: "u"})
}
