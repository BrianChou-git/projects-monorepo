package handler

import (
	"errors"
	"net/http"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apperrors"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	result, err := h.svc.GetStats(r.Context(), code)
	if errors.Is(err, apperrors.ErrNotFound) {
		writeError(w, "NOT_FOUND", "short code not found", http.StatusNotFound)
		return
	}
	if err != nil {
		writeError(w, "INTERNAL_ERROR", "something went wrong", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, result)
}
