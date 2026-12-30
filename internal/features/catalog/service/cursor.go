package service

import (
	"encoding/base64"
	"encoding/json"
	"regexp"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

var uuidFormat = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type cursor struct {
	Sort      string `json:"s"`
	Period    string `json:"p"`
	SortValue int64  `json:"v"`
	TieValue  int64  `json:"t"`
	ID        string `json:"id"`
}

func encodeCursor(position dto.Position, sort, period string) string {
	raw, _ := json.Marshal(cursor{
		Sort:      sort,
		Period:    period,
		SortValue: position.SortValue,
		TieValue:  position.TieValue,
		ID:        position.ID,
	})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(encoded, sort, period string) (dto.Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return dto.Position{}, shared.ErrInvalidCursor
	}

	var c cursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return dto.Position{}, shared.ErrInvalidCursor
	}
	if c.Sort != sort || c.Period != period || !uuidFormat.MatchString(c.ID) {
		return dto.Position{}, shared.ErrInvalidCursor
	}
	return dto.Position{SortValue: c.SortValue, TieValue: c.TieValue, ID: c.ID}, nil
}
