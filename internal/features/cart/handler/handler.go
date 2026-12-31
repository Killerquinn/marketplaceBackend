// Package handler exposes the cart over HTTP.
package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/request"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

const maxBodyBytes = 32 << 10

type Service interface {
	Get(ctx context.Context, userID string) (dto.Cart, error)
	SetItem(ctx context.Context, userID, offerID string, quantity int) (dto.Cart, error)
	RemoveItem(ctx context.Context, userID, offerID string) (dto.Cart, error)
	Merge(ctx context.Context, userID string, guest []dto.GuestItem) (dto.MergedCart, error)
}

type Handler struct {
	service Service
}

// Register mounts the cart routes. All of them need middlewares.RequireSession.
func Register(r chi.Router, service Service) *Handler {
	h := &Handler{service: service}

	r.Route("/cart", func(r chi.Router) {
		r.Use(middleware.AllowContentType("application/json"))

		r.Get("/", h.get)
		r.Put("/items/{offer_id}", h.setItem)
		r.Delete("/items/{offer_id}", h.removeItem)
		r.Post("/merge", h.merge)
	})

	return h
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		writeError(w, shared.ErrUnauthorized)
		return
	}

	cart, err := h.service.Get(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, cart)
}

func (h *Handler) setItem(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		writeError(w, shared.ErrUnauthorized)
		return
	}
	offerID, ok := dto.NormalizeOfferID(chi.URLParam(r, "offer_id"))
	if !ok {
		writeError(w, shared.ErrOfferNotFound)
		return
	}

	var req dto.SetItemRequest
	if !request.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}
	if req.Quantity == nil {
		writeError(w, shared.ErrInvalidQuantity)
		return
	}

	cart, err := h.service.SetItem(r.Context(), user.ID, offerID, *req.Quantity)
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, cart)
}

func (h *Handler) removeItem(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		writeError(w, shared.ErrUnauthorized)
		return
	}
	offerID, ok := dto.NormalizeOfferID(chi.URLParam(r, "offer_id"))
	if !ok {
		writeError(w, shared.ErrOfferNotFound)
		return
	}

	cart, err := h.service.RemoveItem(r.Context(), user.ID, offerID)
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, cart)
}

func (h *Handler) merge(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		writeError(w, shared.ErrUnauthorized)
		return
	}

	var req dto.MergeRequest
	if !request.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}

	cart, err := h.service.Merge(r.Context(), user.ID, req.Items)
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, cart)
}

func writeError(w http.ResponseWriter, err error) {
	var stock shared.NotEnoughStockError
	switch {
	case errors.As(err, &stock):
		respond.JSON(w, http.StatusConflict, map[string]any{"error": stock.Error(), "available_count": stock.Available})
	case errors.Is(err, shared.ErrCartCurrency):
		respond.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, shared.ErrInvalidQuantity), errors.Is(err, shared.ErrInvalidMergeQuantity):
		respond.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, shared.ErrOfferNotFound):
		respond.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, shared.ErrUnauthorized):
		respond.Error(w, http.StatusUnauthorized, err.Error())
	default:
		zap.L().Error("cart request failed", zap.Error(err))
		respond.Error(w, http.StatusInternalServerError, "internal error")
	}
}
