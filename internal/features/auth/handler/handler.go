// Package handler exposes the auth use cases over HTTP.
package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/request"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

const (
	maxBodyBytes       = 4 << 10
	maxUserAgentLength = 512
)

type Service interface {
	Register(ctx context.Context, email string) (*dto.DemoReveal, error)
	VerifyRegistration(ctx context.Context, email, code string, client dto.ClientInfo) (dto.NewSession, error)
	Login(ctx context.Context, email string) (*dto.DemoReveal, error)
	VerifyLogin(ctx context.Context, token string, client dto.ClientInfo) (dto.NewSession, error)
	Logout(ctx context.Context, sessionID string) error
	LogoutAll(ctx context.Context, userID string) error
}

type IPLimiter interface {
	LimitByIP(next http.Handler) http.Handler
}

type EmailLimiter interface {
	Allow(key string) bool
}

type Handler struct {
	service      Service
	emailLimiter EmailLimiter
}

// Register mounts the public auth routes. The returned Handler has the protected ones: Logout and LogoutAll.
func Register(r chi.Router, service Service, ipLimiter IPLimiter, emailLimiter EmailLimiter) *Handler {
	h := &Handler{service: service, emailLimiter: emailLimiter}

	r.Route("/auth", func(r chi.Router) {
		r.Use(middleware.AllowContentType("application/json"))

		r.Group(func(r chi.Router) {
			r.Use(ipLimiter.LimitByIP)
			r.Post("/register", h.register)
			r.Post("/register/verify", h.verifyRegistration)
			r.Post("/login", h.login)
		})

		r.Post("/magic", h.verifyLogin)
	})

	return h
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if !request.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}

	email, err := dto.NormalizeEmail(req.Email)
	if err != nil {
		respond.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.emailLimiter.Allow(email) {
		respond.Error(w, http.StatusTooManyRequests, "too many requests")
		return
	}

	demo, err := h.service.Register(r.Context(), email)
	if err != nil {
		internalError(w, err)
		return
	}
	respondSent(w, "If this email can be registered, we sent a code to it", "demo_code", demo)
}

func (h *Handler) verifyRegistration(w http.ResponseWriter, r *http.Request) {
	var req dto.VerifyRegistrationRequest
	if !request.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}

	email, err := dto.NormalizeEmail(req.Email)
	if err != nil {
		respond.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	session, err := h.service.VerifyRegistration(r.Context(), email, strings.TrimSpace(req.Code), clientInfo(r))
	if errors.Is(err, shared.ErrInvalidCode) {
		respond.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	setSessionCookie(w, session)
	respond.JSON(w, http.StatusCreated, map[string]string{"message": "Account created, you are logged in"})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if !request.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}

	email, err := dto.NormalizeEmail(req.Email)
	if err != nil {
		respond.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.emailLimiter.Allow(email) {
		respond.Error(w, http.StatusTooManyRequests, "too many requests")
		return
	}

	demo, err := h.service.Login(r.Context(), email)
	if err != nil {
		internalError(w, err)
		return
	}
	respondSent(w, "If this email is registered, we sent a login link to it", "demo_link", demo)
}

func (h *Handler) verifyLogin(w http.ResponseWriter, r *http.Request) {
	var req dto.MagicLinkRequest
	if !request.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}

	session, err := h.service.VerifyLogin(r.Context(), req.Token, clientInfo(r))
	if errors.Is(err, shared.ErrInvalidLink) {
		respond.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}

	setSessionCookie(w, session)
	respond.JSON(w, http.StatusOK, map[string]string{"message": "Logged in"})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		respond.Error(w, http.StatusUnauthorized, shared.ErrUnauthorized.Error())
		return
	}

	if err := h.service.Logout(r.Context(), user.SessionID); err != nil {
		internalError(w, err)
		return
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok {
		respond.Error(w, http.StatusUnauthorized, shared.ErrUnauthorized.Error())
		return
	}

	if err := h.service.LogoutAll(r.Context(), user.ID); err != nil {
		internalError(w, err)
		return
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// respondSent adds demoField only in demo mode. It is null if there was nothing to send.
func respondSent(w http.ResponseWriter, message, demoField string, demo *dto.DemoReveal) {
	body := map[string]any{"message": message}
	if demo != nil {
		body["message"] = "Demo mode: no email was sent"
		body[demoField] = nil
		if demo.Value != "" {
			body[demoField] = demo.Value
		}
	}
	respond.JSON(w, http.StatusAccepted, body)
}

func setSessionCookie(w http.ResponseWriter, session dto.NewSession) {
	http.SetCookie(w, &http.Cookie{
		Name:     middlewares.SessionCookie,
		Value:    session.Token,
		Path:     "/",
		Expires:  session.ExpiresAt,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     middlewares.SessionCookie,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clientInfo(r *http.Request) dto.ClientInfo {
	userAgent := r.UserAgent()
	if len(userAgent) > maxUserAgentLength {
		userAgent = userAgent[:maxUserAgentLength]
	}
	return dto.ClientInfo{
		IP:        middlewares.ClientIP(r),
		UserAgent: strings.ToValidUTF8(userAgent, ""),
	}
}

func internalError(w http.ResponseWriter, err error) {
	zap.L().Error("auth request failed", zap.Error(err))
	respond.Error(w, http.StatusInternalServerError, "internal error")
}
