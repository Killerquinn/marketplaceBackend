// Package request reads JSON request bodies.
package request

import (
	"encoding/json"
	"net/http"

	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/respond"
)

// DecodeJSON reads the body into dst. If it can't, it answers 400 and returns false.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}
