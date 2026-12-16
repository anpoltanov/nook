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

func TestSplitCommandKeepsUserArguments(t *testing.T) {
	cmd, args, err := splitCommand([]string{"user", "add", "andrey", "--admin"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd != "user" || len(args) != 3 || args[0] != "add" || args[1] != "andrey" || args[2] != "--admin" {
		t.Fatalf("cmd %q args %#v", cmd, args)
	}
	cmd, args, err = splitCommand([]string{"user", "password", "andrey"})
	if err != nil || cmd != "user" || len(args) != 2 {
		t.Fatalf("password cmd %q args %#v err %v", cmd, args, err)
	}
	if _, _, err := splitCommand([]string{"serve", "extra"}); err == nil {
		t.Fatal("serve should reject an extra argument")
	}
}
