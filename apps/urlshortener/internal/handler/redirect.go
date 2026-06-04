package handler

import (
	"errors"
	"net/http"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apperrors"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	originalURL, err := h.svc.GetURL(r.Context(), code)
	if errors.Is(err, apperrors.ErrNotFound) {
		writeError(w, "NOT_FOUND", "short code not found", http.StatusNotFound)
		return
	}
	if errors.Is(err, apperrors.ErrExpired) {
		writeError(w, "EXPIRED", "this link has expired", http.StatusGone)
		return
	}
	if err != nil {
		writeError(w, "INTERNAL_ERROR", "something went wrong", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, originalURL, http.StatusFound)
}
