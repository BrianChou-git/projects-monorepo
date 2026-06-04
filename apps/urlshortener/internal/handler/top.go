package handler

import (
	"net/http"
)

func (h *Handler) Top(w http.ResponseWriter, r *http.Request) {
	results, err := h.svc.GetTopURLs(r.Context(), 10)
	if err != nil {
		writeError(w, "INTERNAL_ERROR", "something went wrong", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, results)
}
