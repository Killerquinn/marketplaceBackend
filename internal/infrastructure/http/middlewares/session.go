package middlewares

import (
	"context"
	"errors"
	"net/http"

	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

const SessionCookie = "session"

type userKey struct{}

type Authenticator interface {
	Authenticate(ctx context.Context, sessionToken string) (dto.CurrentUser, error)
}

// RequireSession lets only signed-in users through and adds the user to the context.
func RequireSession(auth Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookie)
			if err != nil {
				respond.Error(w, http.StatusUnauthorized, shared.ErrUnauthorized.Error())
				return
			}

			user, err := auth.Authenticate(r.Context(), cookie.Value)
			if errors.Is(err, shared.ErrUnauthorized) {
				respond.Error(w, http.StatusUnauthorized, err.Error())
				return
			}
			if err != nil {
				zap.L().Error("session check failed", zap.Error(err))
				respond.Error(w, http.StatusInternalServerError, "internal error")
				return
			}

			ctx := context.WithValue(r.Context(), userKey{}, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func UserFromContext(ctx context.Context) (dto.CurrentUser, bool) {
	user, ok := ctx.Value(userKey{}).(dto.CurrentUser)
	return user, ok
}
