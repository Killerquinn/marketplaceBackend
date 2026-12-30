package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
)

type fakeService struct {
	req    dto.ListRequest
	slug   string
	called bool
	page   dto.Page
	err    error
}

func (f *fakeService) List(_ context.Context, req dto.ListRequest) (dto.Page, error) {
	f.req, f.called = req, true
	return f.page, f.err
}

func (f *fakeService) Filters(context.Context) (dto.Filters, error) {
	return dto.Filters{MinPriceCents: 199}, f.err
}

func get(service Service, target string) *httptest.ResponseRecorder {
	router := chi.NewRouter()
	Register(router, service)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestListParsesEveryParameter(t *testing.T) {
	service := &fakeService{}
	rec := get(service, "/catalog?type=game,gift_card&platform=Steam,%20xbox,&region=europe&min_price=0&max_price=3000"+
		"&q=%20elden%20&sort=popular&period=week&cursor=abc&limit=10")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}

	minPrice, maxPrice := 0, 3000
	want := dto.ListRequest{
		Types:     []string{"game", "gift_card"},
		Platforms: []string{"steam", "xbox"},
		Regions:   []string{"EUROPE"},
		MinPrice:  &minPrice,
		MaxPrice:  &maxPrice,
		Search:    "elden",
		Sort:      "popular",
		Period:    "week",
		Cursor:    "abc",
		Limit:     10,
	}
	if !reflect.DeepEqual(service.req, want) {
		t.Errorf("got %+v, want %+v", service.req, want)
	}
}

func TestListWithoutParameters(t *testing.T) {
	service := &fakeService{}
	if rec := get(service, "/catalog"); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !reflect.DeepEqual(service.req, dto.ListRequest{}) {
		t.Errorf("empty parameters must stay empty, got %+v", service.req)
	}
}

func TestListRejectsBadParameters(t *testing.T) {
	for _, query := range []string{
		"min_price=abc", "min_price=1.5", "max_price=99999999999",
		"limit=0", "limit=-1", "limit=abc",
		"q=%00", "q=%ff", "platform=%00",
	} {
		t.Run(query, func(t *testing.T) {
			service := &fakeService{}
			if rec := get(service, "/catalog?"+query); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
			if service.called {
				t.Error("service was called")
			}
		})
	}
}

func TestServiceErrors(t *testing.T) {
	for _, err := range badRequestErrors {
		rec := get(&fakeService{err: err}, "/catalog")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "error") {
			t.Errorf("%v: status = %d, want 400", err, rec.Code)
		}
	}

	for _, path := range []string{"/catalog", "/catalog/filters"} {
		rec := get(&fakeService{err: errors.New("secret db details")}, path)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status = %d, want 500", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("%s: internal error leaked", path)
		}
	}
}

func TestListJSON(t *testing.T) {
	total := 1
	service := &fakeService{page: dto.Page{
		Products: []dto.Product{{Slug: "elden-ring", PriceCents: 3499, Position: dto.Position{ID: "hidden"}}},
		Total:    &total,
	}}
	want := `{"products":[{"slug":"elden-ring","title":"","cover_url":null,"type":"","platform":"","region":"",` +
		`"price_cents":3499,"list_price_cents":null,"discount_percent":null,"currency":""}],"next_cursor":null,"total":1}`
	if got := strings.TrimSpace(get(service, "/catalog").Body.String()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestFilters(t *testing.T) {
	rec := get(&fakeService{}, "/catalog/filters")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"min_price_cents":199`) {
		t.Errorf("status = %d, body %s", rec.Code, rec.Body)
	}
}
