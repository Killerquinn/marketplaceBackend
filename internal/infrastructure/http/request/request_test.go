package request

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	for body, want := range map[string]bool{
		`{"name":"a"}`:             true,
		``:                         false,
		`{`:                        false,
		`{"name":1}`:               false,
		`{"name":"far too long!"}`: false,
	} {
		var dst struct {
			Name string `json:"name"`
		}
		rec := httptest.NewRecorder()
		ok := DecodeJSON(rec, httptest.NewRequest("POST", "/", strings.NewReader(body)), &dst, 20)
		if ok != want || (!ok && rec.Code != 400) || (ok && dst.Name != "a") {
			t.Errorf("%q: ok = %v, status = %d, name = %q", body, ok, rec.Code, dst.Name)
		}
	}
}
