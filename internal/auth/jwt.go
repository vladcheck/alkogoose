// Package auth provides JWT signing/verification, bcrypt passwords,
// refresh-token rotation, and HTTP bearer middleware.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type UserRole = string

const (
	BuyerRole UserRole = "buyer"
	AdminRole UserRole = "admin"
)

// TTLs mandated by the Slice E brief.
const (
	AccessTTL  = 15 * time.Minute
	RefreshTTL = 168 * time.Hour
)

// ErrUnauthorized is returned for expired/invalid tokens and refresh reuse.
var ErrUnauthorized = errors.New("unauthorized")

// Claims carried in access tokens.
type Claims struct {
	UserID string     `json:"sub"`
	Roles  []UserRole `json:"roles"`
	Exp    int64      `json:"exp"`
	JTI    string     `json:"jti"`
}

// Manager signs access tokens (stateless HS256) and tracks single-use
// refresh tokens with family revocation.
type Manager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration

	mu      sync.Mutex
	refresh map[string]refreshEntry // token -> entry
	revoked map[string]string       // consumed token -> family (reuse detection)
}

type refreshEntry struct {
	userID string
	family string
	exp    time.Time
}

// NewManager builds a Manager with brief-mandated TTLs.
func NewManager(secret string) *Manager {
	return NewManagerWithTTL(secret, AccessTTL, RefreshTTL)
}

// NewManagerWithTTL allows tests to inject custom TTLs.
func NewManagerWithTTL(secret string, accessTTL, refreshTTL time.Duration) *Manager {
	return &Manager{
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		refresh:    make(map[string]refreshEntry),
		revoked:    make(map[string]string),
		mu:         sync.Mutex{},
	}
}

// SignAccess issues a stateless HS256 access token.
func (m *Manager) SignAccess(userID string, roles []UserRole) (string, error) {
	c := Claims{
		UserID: userID,
		Roles:  roles,
		Exp:    time.Now().Add(m.accessTTL).Unix(),
		JTI:    uuid.NewString(),
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	p := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(p))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return p + "." + sig, nil
}

// ParseAccess verifies signature and expiry.
func (m *Manager) ParseAccess(tok string) (Claims, error) {
	var zero Claims
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return zero, fmt.Errorf("%w: malformed token", ErrUnauthorized)
	}
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(parts[0]))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(parts[1])) {
		return zero, fmt.Errorf("%w: bad signature", ErrUnauthorized)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return zero, fmt.Errorf("%w: bad payload", ErrUnauthorized)
	}
	var c Claims
	err = json.Unmarshal(raw, &c)
	if err != nil {
		return zero, fmt.Errorf("%w: bad payload", ErrUnauthorized)
	}
	if time.Now().Unix() > c.Exp {
		return zero, fmt.Errorf("%w: token expired", ErrUnauthorized)
	}

	return c, nil
}

// NewRefresh mints a single-use opaque refresh token.
func (m *Manager) NewRefresh(userID string) (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	if err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b[:])
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refresh[tok] = refreshEntry{
		userID: userID,
		family: uuid.NewString(),
		exp:    time.Now().Add(m.refreshTTL),
	}

	return tok, nil
}

// RotateRefresh consumes a refresh token and issues its replacement.
// Reuse of a consumed token revokes the whole family and returns 401.
func (m *Manager) RotateRefresh(old string) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.refresh[old]
	if !ok {
		if fam, reused := m.revoked[old]; reused {
			for tok, en := range m.refresh {
				if en.family == fam {
					delete(m.refresh, tok)
				}
			}

			return "", "", fmt.Errorf("%w: refresh reuse detected, family revoked", ErrUnauthorized)
		}

		return "", "", fmt.Errorf("%w: unknown refresh token", ErrUnauthorized)
	}
	if time.Now().After(e.exp) {
		delete(m.refresh, old)

		return "", "", fmt.Errorf("%w: refresh expired", ErrUnauthorized)
	}
	delete(m.refresh, old)
	m.revoked[old] = e.family
	var b [32]byte
	_, err := rand.Read(b[:])
	if err != nil {
		return "", "", err
	}
	next := base64.RawURLEncoding.EncodeToString(b[:])
	m.refresh[next] = refreshEntry{
		userID: e.userID,
		family: e.family,
		exp:    time.Now().Add(m.refreshTTL),
	}

	return next, e.userID, nil
}

// RefreshUserID returns the owner of a live refresh token.
func (m *Manager) RefreshUserID(tok string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.refresh[tok]
	if !ok || time.Now().After(e.exp) {
		return "", false
	}

	return e.userID, true
}

// RevokeRefresh drops a single refresh token (logout).
func (m *Manager) RevokeRefresh(tok string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.refresh, tok)
}

// RevokeUser drops all refresh tokens of a user (account deletion).
func (m *Manager) RevokeUser(userID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for tok, en := range m.refresh {
		if en.userID == userID {
			delete(m.refresh, tok)
		}
	}
}

// RevokeFamily revokes all tokens of a family (reuse detected).
func (m *Manager) RevokeFamily(family string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for tok, e := range m.refresh {
		if e.family == family {
			delete(m.refresh, tok)
		}
	}
}

// FamilyOf returns the family id for reuse detection bookkeeping.
func (m *Manager) FamilyOf(tok string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.refresh[tok]
	if !ok {
		return "", false
	}

	return e.family, true
}
