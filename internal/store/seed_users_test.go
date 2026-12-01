package store

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
)

func TestSeedUsers(t *testing.T) {
	t.Parallel()
	s := NewMemory()
	if got := s.SeedUsers("h1", "h2"); got != 20 {
		t.Fatalf("first SeedUsers=%d, want 20", got)
	}
	if _, total := s.ListUsers(1, 100); total != 20 {
		t.Fatalf("total users=%d, want 20", total)
	}

	admins, buyers := 0, 0
	_, total := s.ListUsers(1, 100)
	users, _ := s.ListUsers(1, total)
	for _, u := range users {
		switch u.Role {
		case auth.AdminRole:
			admins++
		case auth.BuyerRole:
			buyers++
		default:
			t.Fatalf("user %s has unexpected role %q", u.Email, u.RoleString())
		}
		if s.ProfileOf(u.ID).FullName == "" {
			t.Fatalf("user %s has empty FullName", u.Email)
		}
		if u.Role == auth.BuyerRole && len(s.AddressesOf(u.ID)) < 1 {
			t.Fatalf("buyer %s has no address", u.Email)
		}
	}
	if admins != 3 {
		t.Fatalf("admins=%d, want 3", admins)
	}
	if buyers != 17 {
		t.Fatalf("buyers=%d, want 17", buyers)
	}

	admin, err := s.UserByEmail("admin@alkogoose.local")
	if err != nil {
		t.Fatalf("admin@alkogoose.local missing: %v", err)
	}
	if admin.Role != auth.AdminRole {
		t.Fatalf("admin@alkogoose.local role=%q, want admin", admin.RoleString())
	}

	if got := s.SeedUsers("h1", "h2"); got != 0 {
		t.Fatalf("second SeedUsers=%d, want 0", got)
	}
}
