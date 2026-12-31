package dto

import "testing"

func TestNormalizeOfferID(t *testing.T) {
	const id = "0a1b2c3d-0000-4000-8000-00000000000f"
	for _, raw := range []string{id, "0A1B2C3D-0000-4000-8000-00000000000F"} {
		if got, ok := NormalizeOfferID(raw); !ok || got != id {
			t.Errorf("%q: got %q, %v", raw, got, ok)
		}
	}
	for _, raw := range []string{"", "1", "not-a-uuid", id + "0", "zz1b2c3d-0000-4000-8000-00000000000f"} {
		if got, ok := NormalizeOfferID(raw); ok {
			t.Errorf("%q was accepted as %q", raw, got)
		}
	}
}
