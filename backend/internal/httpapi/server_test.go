package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/playback/backend/internal/config"
	"github.com/playback/backend/internal/model"
)

func newTestServer() http.Handler {
	return NewServer(config.Config{
		Port:           "8080",
		AllowedOrigins: []string{"http://localhost:3000"},
		ProxyImages:    true,
		PublicBaseURL:  "http://localhost:8080",
	}).Router()
}

func TestHomeAndSearchRoutes(t *testing.T) {
	router := newTestServer()

	req := httptest.NewRequest(http.MethodGet, "/api/app/home", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("home status = %d, want 200", rec.Code)
	}

	var home model.HomeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &home); err != nil {
		t.Fatalf("decode home: %v", err)
	}
	if len(home.Hero) == 0 || len(home.Feed) == 0 {
		t.Fatal("expected populated hero and feed shelves")
	}

	searchReq := httptest.NewRequest(http.MethodGet, "/api/search?q=bat", nil)
	searchRec := httptest.NewRecorder()
	router.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search status = %d, want 200", searchRec.Code)
	}
}

func TestImageProxyRejectsInvalidInputs(t *testing.T) {
	router := newTestServer()

	for _, target := range []string{
		"/api/images/tmdb/w999/test.jpg",
		"/api/images/anilist?url=https://evil.example.com/a.jpg",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", target, rec.Code)
		}
	}
}
