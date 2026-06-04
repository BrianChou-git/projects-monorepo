package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
)

type shortenRequest struct {
	OriginalURL string  `json:"original_url"`
	CustomCode  string  `json:"custom_code"`
	ExpiresAt   *string `json:"expires_at"`
}

func (h *Handler) Shorten(w http.ResponseWriter, r *http.Request) {
	var req shortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}

	if req.OriginalURL == "" {
		writeError(w, "MISSING_URL", "original_url is required", http.StatusBadRequest)
		return
	}
	parsed, err := url.ParseRequestURI(req.OriginalURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		writeError(w, "INVALID_URL", "original_url must be a valid http or https URL", http.StatusBadRequest)
		return
	}
	if len(req.OriginalURL) > 2048 {
		writeError(w, "URL_TOO_LONG", "original_url must be 2048 characters or less", http.StatusBadRequest)
		return
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			writeError(w, "INVALID_EXPIRES_AT", "expires_at must be in RFC3339 format e.g. 2026-12-31T23:59:59Z", http.StatusBadRequest)
			return
		}
		if t.Before(time.Now()) {
			writeError(w, "INVALID_EXPIRES_AT", "expires_at must be in the future", http.StatusBadRequest)
			return
		}
		expiresAt = &t
	}

	result, err := h.svc.CreateURL(r.Context(), apptypes.CreateURLParams{
		OriginalURL: req.OriginalURL,
		CustomCode:  req.CustomCode,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		slog.Error("failed to create url", "error", err)
		writeError(w, "INTERNAL_ERROR", "failed to create short url", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, result)
}
