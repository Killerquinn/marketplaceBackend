package handler

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func (h *Handler) product(w http.ResponseWriter, r *http.Request) {
	slug, err := url.PathUnescape(chi.URLParam(r, "slug"))
	if err != nil || !isValidText(slug) {
		respond.Error(w, http.StatusNotFound, shared.ErrProductNotFound.Error())
		return
	}

	product, err := h.service.Product(r.Context(), slug)
	if errors.Is(err, shared.ErrProductNotFound) {
		respond.Error(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, product)
}
