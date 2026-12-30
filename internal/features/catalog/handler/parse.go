package handler

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func parseListRequest(query url.Values) (dto.ListRequest, error) {
	for _, values := range query {
		for _, value := range values {
			if !isValidText(value) {
				return dto.ListRequest{}, shared.ErrInvalidText
			}
		}
	}

	req := dto.ListRequest{
		Types:     parseList(strings.ToLower(query.Get("type"))),
		Platforms: parseList(strings.ToLower(query.Get("platform"))),
		Regions:   parseList(strings.ToUpper(query.Get("region"))),
		Search:    strings.TrimSpace(query.Get("q")),
		Sort:      query.Get("sort"),
		Period:    query.Get("period"),
		Cursor:    query.Get("cursor"),
	}

	var err error
	if req.MinPrice, err = parsePrice(query.Get("min_price")); err != nil {
		return dto.ListRequest{}, err
	}
	if req.MaxPrice, err = parsePrice(query.Get("max_price")); err != nil {
		return dto.ListRequest{}, err
	}

	if raw := query.Get("limit"); raw != "" {
		req.Limit, err = strconv.Atoi(raw)
		if err != nil || req.Limit < 1 {
			return dto.ListRequest{}, shared.ErrInvalidLimit
		}
	}
	return req, nil
}

// isValidText reports whether Postgres accepts the text. Without this check the query fails with a 500.
func isValidText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

// parseList splits "steam,xbox". It returns nil for an empty filter.
func parseList(raw string) []string {
	var values []string
	for value := range strings.SplitSeq(raw, ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func parsePrice(raw string) (*int, error) {
	if raw == "" {
		return nil, nil
	}
	cents, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return nil, shared.ErrInvalidPrice
	}
	price := int(cents)
	return &price, nil
}
