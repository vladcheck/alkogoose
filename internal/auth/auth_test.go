package auth_test

import (
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
)

func TestPasswordHashAndVerify(t *testing.T) {
	t.Parallel()
	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "secret123" {
		t.Fatal("password stored in plain text")
	}
	if err := auth.CheckPassword(hash, "secret123"); err != nil {
		t.Fatalf("CheckPassword valid: %v", err)
	}
	if err := auth.CheckPassword(hash, "wrong"); err == nil {
		t.Fatal("CheckPassword accepted wrong password")
	}
}

func TestAccessTokenRoundTrip(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("testsecret")
	tok, err := m.SignAccess("user-1", []auth.UserRole{auth.BuyerRole})
	if err != nil {
		t.Fatalf("SignAccess: %v", err)
	}
	claims, err := m.ParseAccess(tok)
	if err != nil {
		t.Fatalf("ParseAccess: %v", err)
	}
	if claims.UserID != "user-1" {
		t.Fatalf("UserID = %q", claims.UserID)
	}
}

func TestAccessTokenRejectsGarbage(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("testsecret")
	if _, err := m.ParseAccess("garbage"); err == nil {
		t.Fatal("expected error for garbage token")
	}
	other := auth.NewManager("other-secret")
	tok, _ := other.SignAccess("u", []auth.UserRole{auth.BuyerRole})
	if _, err := m.ParseAccess(tok); err == nil {
		t.Fatal("expected error for wrong-secret token")
	}
}

func TestRefreshRotationSingleUse(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("testsecret")
	r1, err := m.NewRefresh("user-1")
	if err != nil {
		t.Fatalf("NewRefresh: %v", err)
	}
	r2, _, err := m.RotateRefresh(r1)
	if err != nil {
		t.Fatalf("RotateRefresh: %v", err)
	}
	if r2 == r1 {
		t.Fatal("rotated token identical")
	}
	if _, _, err := m.RotateRefresh(r1); err == nil {
		t.Fatal("expected reuse of old refresh token to fail")
	}
}

func TestRefreshLogoutRevokes(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("testsecret")
	r1, _ := m.NewRefresh("user-1")
	m.RevokeRefresh(r1)
	if _, _, err := m.RotateRefresh(r1); err == nil {
		t.Fatal("expected revoked refresh token to fail")
	}
}

func TestExpiredAccessRejected(t *testing.T) {
	t.Parallel()
	m := auth.NewManagerWithTTL("s", -time.Hour, time.Hour)
	tok, _ := m.SignAccess("u", []auth.UserRole{auth.BuyerRole})
	if _, err := m.ParseAccess(tok); err == nil {
		t.Fatal("expected expired token to fail")
	}
}
