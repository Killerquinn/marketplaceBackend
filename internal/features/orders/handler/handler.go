// Package handler exposes the orders over HTTP.
package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

type Service interface {
	Create(ctx context.Context, userID string) (dto.Order, error)
	Pay(ctx context.Context, userID, orderID string) (dto.Order, error)
	List(ctx context.Context, userID, cursor string, limit int) (dto.Page, error)
	Get(ctx context.Context, userID, orderID string) (dto.Order, error)
}

type Handler struct {
	service Service
}

// Register mounts the orders routes. All of them need middlewares.RequireSession.
func Register(r chi.Router, service Service) *Handler {
	h := &Handler{service: service}

	r.Route("/orders", func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Get("/{id}", h.get)
		r.Post("/{id}/pay", h.pay)
	})

	return h
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		writeError(w, shared.ErrUnauthorized)
		return
	}

	order, err := h.service.Create(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusCreated, order)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		writeError(w, shared.ErrUnauthorized)
		return
	}

	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		var err error
		if limit, err = strconv.Atoi(raw); err != nil || limit < 1 {
			writeError(w, shared.ErrInvalidOrdersLimit)
			return
		}
	}

	page, err := h.service.List(r.Context(), user.ID, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, page)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	h.withOrder(w, r, h.service.Get)
}

func (h *Handler) pay(w http.ResponseWriter, r *http.Request) {
	h.withOrder(w, r, h.service.Pay)
}

func (h *Handler) withOrder(w http.ResponseWriter, r *http.Request, use func(ctx context.Context, userID, orderID string) (dto.Order, error)) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		writeError(w, shared.ErrUnauthorized)
		return
	}
	orderID, ok := shared.NormalizeID(chi.URLParam(r, "id"))
	if !ok {
		writeError(w, shared.ErrOrderNotFound)
		return
	}

	order, err := use(r.Context(), user.ID, orderID)
	if err != nil {
		writeError(w, err)
		return
	}
	// The response may hold key codes.
	w.Header().Set("Cache-Control", "no-store")
	respond.JSON(w, http.StatusOK, order)
}

// statuses maps errors whose text can be shown to the user.
var statuses = map[error]int{
	shared.ErrUnauthorized:        http.StatusUnauthorized,
	shared.ErrEmptyCart:           http.StatusBadRequest,
	shared.ErrInvalidOrdersLimit:  http.StatusBadRequest,
	shared.ErrInvalidOrdersCursor: http.StatusBadRequest,
	shared.ErrOrderNotFound:       http.StatusNotFound,
	shared.ErrOrderClosed:         http.StatusConflict,
	shared.ErrOrderExpired:        http.StatusConflict,
	shared.ErrPaymentDeclined:     http.StatusPaymentRequired,
}

func writeError(w http.ResponseWriter, err error) {
	var unavailable shared.UnavailableItemsError
	if errors.As(err, &unavailable) {
		respond.JSON(w, http.StatusConflict, map[string]any{"error": unavailable.Error(), "items": unavailable.Items})
		return
	}
	var pending shared.PendingOrderError
	if errors.As(err, &pending) {
		respond.JSON(w, http.StatusConflict, map[string]string{"error": pending.Error(), "order_id": pending.OrderID})
		return
	}
	for target, status := range statuses {
		if errors.Is(err, target) {
			respond.Error(w, status, target.Error())
			return
		}
	}
	zap.L().Error("orders request failed", zap.Error(err))
	respond.Error(w, http.StatusInternalServerError, "internal error")
}
