package dto

import (
	"errors"
	"strings"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func TestNormalizeEmail(t *testing.T) {
	tests := []struct {
		name, in, want string
		wantErr        error
	}{
		{"lowercases and trims", "  John@Test.COM ", "john@test.com", nil},
		{"empty", "", "", shared.ErrInvalidEmail},
		{"no domain", "john", "", shared.ErrInvalidEmail},
		{"display name", "John <john@test.com>", "", shared.ErrInvalidEmail},
		{"two addresses", "a@test.com, b@test.com", "", shared.ErrInvalidEmail},
		{"too long for the column", strings.Repeat("a", 250) + "@test.com", "", shared.ErrInvalidEmail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeEmail(tt.in)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
