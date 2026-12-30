package genfuncs

import (
	"regexp"
	"testing"
)

func TestGenerate(t *testing.T) {
	code := func() string {
		c, err := GenerateCode()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	tests := []struct {
		name     string
		generate func() string
		format   string
	}{
		{"code", code, `^\d{6}$`},
		{"token", GenerateToken, `^[A-Za-z0-9_-]{43}$`},
		{"username", GenerateUsername, `^user_[0-9a-f]{8}$`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format := regexp.MustCompile(tt.format)
			seen := map[string]bool{}
			for range 100 {
				got := tt.generate()
				if !format.MatchString(got) {
					t.Fatalf("%q doesn't match %s", got, tt.format)
				}
				seen[got] = true
			}
			if len(seen) < 90 {
				t.Errorf("only %d different values out of 100", len(seen))
			}
		})
	}
}
