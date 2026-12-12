package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckHealth(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(ok.Close)
	if err := checkHealth(ok.URL); err != nil {
		t.Fatal(err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(bad.Close)
	if err := checkHealth(bad.URL); err == nil {
		t.Fatal("expected error for non-200")
	}

	ok.Close()
	if err := checkHealth(ok.URL); err == nil {
		t.Fatal("expected error for a closed server")
	}
}
