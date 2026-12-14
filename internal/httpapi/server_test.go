package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/art003/workshop-desk/internal/store"

	_ "modernc.org/sqlite"
)

func TestAPICreateAndGet(t *testing.T) {
	st, err := store.Open("sqlite", "file:memapi?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv := New(st, nil, "")
	body := `{"title":"датчик","shop":"КИПиА","asset":"LT-1","priority":"high"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tickets", strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id := int(created["id"].(float64))
	get := httptest.NewRequest(http.MethodGet, "/api/v1/tickets/"+strconv.Itoa(id), nil)
	grec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(grec, get)
	if grec.Code != 200 {
		t.Fatalf("get %d %s", grec.Code, grec.Body.String())
	}
}
