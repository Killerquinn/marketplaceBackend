// Package handler exposes the catalog over HTTP.
package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

var badRequestErrors = []error{
	shared.ErrInvalidText,
	shared.ErrInvalidType,
	shared.ErrInvalidPrice,
	shared.ErrInvalidPriceRange,
	shared.ErrInvalidLimit,
	shared.ErrInvalidSort,
	shared.ErrInvalidPeriod,
	shared.ErrInvalidCursor,
	shared.ErrSearchTooLong,
	shared.ErrRelevanceNeedsSearch,
}

type Service interface {
	List(ctx context.Context, req dto.ListRequest) (dto.Page, error)
	Filters(ctx context.Context) (dto.Filters, error)
	Product(ctx context.Context, slug string) (dto.ProductPage, error)
}

type Handler struct {
	service Service
}

func Register(r chi.Router, service Service) *Handler {
	h := &Handler{service: service}

	r.Get("/catalog", h.list)
	r.Get("/catalog/filters", h.filters)
	r.Get("/products/{slug}", h.product)

	return h
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	req, err := parseListRequest(r.URL.Query())
	if err != nil {
		writeError(w, err)
		return
	}

	page, err := h.service.List(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, page)
}

func (h *Handler) filters(w http.ResponseWriter, r *http.Request) {
	filters, err := h.service.Filters(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, filters)
}

func writeError(w http.ResponseWriter, err error) {
	if slices.ContainsFunc(badRequestErrors, func(target error) bool { return errors.Is(err, target) }) {
		respond.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	zap.L().Error("catalog request failed", zap.Error(err))
	respond.Error(w, http.StatusInternalServerError, "internal error")
}
