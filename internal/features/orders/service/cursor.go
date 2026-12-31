package service

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type cursor struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

func encodeCursor(position dto.Position) string {
	raw, _ := json.Marshal(cursor(position))
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(encoded string) (dto.Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return dto.Position{}, shared.ErrInvalidOrdersCursor
	}
	var c cursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return dto.Position{}, shared.ErrInvalidOrdersCursor
	}
	id, ok := shared.NormalizeID(c.ID)
	if !ok {
		return dto.Position{}, shared.ErrInvalidOrdersCursor
	}
	return dto.Position{CreatedAt: c.CreatedAt, ID: id}, nil
}
