package gateway

import (
	"net/http"

	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) handleUploadCreate(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	var body struct {
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		SizeBytes   int64  `json:"size_bytes"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Filename == "" || body.ContentType == "" || body.SizeBytes < 1 {
		writeErr(w, http.StatusBadRequest, "bad_request", "filename, content_type and size_bytes >= 1 required")
		return
	}
	const maxUploadBytes = 5 << 20 // 5 MiB
	if body.SizeBytes > maxUploadBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "payload_too_large", "size_bytes exceeds 5 MiB limit")
		return
	}
	switch body.ContentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif", "image/avif":
	default:
		writeErr(w, http.StatusBadRequest, "bad_request", "content_type must be an image (jpeg/png/webp/gif/avif)")
		return
	}
	up := s.Store.CreateUpload(store.Upload{
		OwnerUserID: u.ID, ObjectKey: body.Filename,
		ContentType: body.ContentType, SizeBytes: body.SizeBytes,
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"upload_id":  up.ID,
		"upload_url": "/v1/uploads/" + up.ID + "/blob",
		"expires_at": up.CreatedAt.AddDate(0, 0, 1).Format("2006-01-02T15:04:05Z07:00"),
	})
}

func (s *Server) handleUploadDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := currentUser(s, r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	if !s.Store.DeleteUpload(r.PathValue("id")) {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUploadConfirm(w http.ResponseWriter, r *http.Request) {
	if _, ok := currentUser(s, r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	up, err := s.Store.ConfirmUpload(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"media_id": up.ID,
		"url":      "/v1/uploads/" + up.ID + "/blob",
	})
}
