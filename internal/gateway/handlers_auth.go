package gateway

import (
	"net/http"
	"strings"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) issueTokens(w http.ResponseWriter, code int, u store.User) {
	roles := []string{roleOf(u)}
	access, err := s.Auth.SignAccess(u.ID, roles)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "token signing failed")
		return
	}
	refresh, err := s.Auth.NewRefresh(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "refresh minting failed")
		return
	}
	writeJSON(w, code, map[string]any{
		"user":          toUserView(u),
		"access_token":  access,
		"refresh_token": refresh,
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if !strings.Contains(body.Email, "@") || len(body.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "bad_request", "email must contain @ and password >= 8 chars")
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "hashing failed")
		return
	}
	u, err := s.Store.CreateUser(body.Email, hash, "buyer")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "email already registered")
		return
	}
	s.issueTokens(w, http.StatusCreated, u)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	u, err := s.Store.UserByEmail(body.Email)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	if err := auth.CheckPassword(u.PasswordHash, body.Password); err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	s.issueTokens(w, http.StatusOK, u)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &body); err != nil || body.RefreshToken == "" {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "refresh_token required")
		return
	}
	next, userID, err := s.Auth.RotateRefresh(body.RefreshToken)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or reused refresh token")
		return
	}
	u, err := s.Store.UserByID(userID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "user not found")
		return
	}
	access, err := s.Auth.SignAccess(u.ID, []string{roleOf(u)})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "token signing failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": access, "refresh_token": next})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &body); err != nil || body.RefreshToken == "" {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "refresh_token required")
		return
	}
	if _, ok := s.Auth.RefreshUserID(body.RefreshToken); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "unknown refresh token")
		return
	}
	s.Auth.RevokeRefresh(body.RefreshToken)
	w.WriteHeader(http.StatusNoContent)
}
