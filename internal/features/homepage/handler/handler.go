// Package handler exposes the homepage over HTTP.
package handler

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
	"go.uber.org/zap"
)

type Service interface {
	Page(ctx context.Context) (dto.Page, error)
}

type Handler struct {
	service Service
}

func Register(r chi.Router, service Service) *Handler {
	h := &Handler{service: service}

	r.Get("/homepage", h.page)

	return h
}

func (h *Handler) page(w http.ResponseWriter, r *http.Request) {
	page, err := h.service.Page(r.Context())
	if err != nil {
		zap.L().Error("homepage request failed", zap.Error(err))
		respond.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	respond.JSON(w, http.StatusOK, page)
}
