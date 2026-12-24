package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtect(t *testing.T) {
	h := protect("s3cret", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for header, want := range map[string]int{"": 401, "Bearer wrong": 401, "Bearer s3cret": 200} {
		r := httptest.NewRequest("GET", "/api/v1/placements", nil)
		r.Header.Set("Authorization", header)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%q: got %d", header, w.Code)
		}
	}
	if loopback("0.0.0.0:8080") || loopback(":8080") || !loopback("127.0.0.1:8080") {
		t.Fatal("loopback check")
	}
}
