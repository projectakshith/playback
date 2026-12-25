package providers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/playback/backend/internal/playback"
)

func TestGetJSONClassifiesNotFoundAsEmpty(t *testing.T) {
	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "movie not found", http.StatusNotFound)
	}))
	defer notFound.Close()
	var out any
	err := getJSON(context.Background(), notFound.Client(), notFound.URL, nil, &out)
	if err == nil || !errors.Is(err, playback.ErrNoSources) {
		t.Fatalf("404 should be ErrNoSources, got %v", err)
	}

	serverError := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream error", http.StatusBadGateway)
	}))
	defer serverError.Close()
	err = getJSON(context.Background(), serverError.Client(), serverError.URL, nil, &out)
	if err == nil || errors.Is(err, playback.ErrNoSources) {
		t.Fatalf("502 should remain a hard provider failure, got %v", err)
	}
}
