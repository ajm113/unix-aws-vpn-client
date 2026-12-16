package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func postSAML(h http.HandlerFunc, value string) *httptest.ResponseRecorder {
	form := url.Values{"SAMLResponse": {value}}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestSAMLServerRepeatPostDoesNotBlock(t *testing.T) {
	handle := &serveHandle{SAMLResponse: make(chan string, 1)}
	h := SAMLServer(handle)

	done := make(chan struct{})
	go func() {
		postSAML(h, "first")
		postSAML(h, "second") // e.g. a browser refresh
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("second POST blocked")
	}

	if got := <-handle.SAMLResponse; got != "first" {
		t.Fatalf("got %q, want the first response", got)
	}
}

func TestSAMLServerRejectsOversizedBody(t *testing.T) {
	handle := &serveHandle{SAMLResponse: make(chan string, 1)}

	rec := postSAML(SAMLServer(handle), strings.Repeat("A", maxSAMLRequestSize+1))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}

	select {
	case <-handle.SAMLResponse:
		t.Fatal("oversized response was accepted")
	default:
	}
}
