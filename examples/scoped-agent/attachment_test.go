package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMeasureURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected RPC authorization")
		}
		switch r.URL.Path {
		case "/large":
			w.Write([]byte(strings.Repeat("a", 1<<20+1)))
		case "/redirect":
			http.Redirect(w, r, "/file", http.StatusFound)
		default:
			w.Write([]byte("ABC"))
		}
	}))
	defer server.Close()
	n, err := measureURL(t.Context(), server.URL+"/file", server.URL)
	if err != nil || n != 3 {
		t.Fatal("missing file")
	}
	for _, pair := range [][2]string{{"/file", "https://other.invalid"}, {"/large", server.URL}, {"/redirect", server.URL}} {
		if _, err := measureURL(t.Context(), server.URL+pair[0]+"?private=example", pair[1]); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe download or error")
		}
	}
}
