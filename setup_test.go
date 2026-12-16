package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadVerified(t *testing.T) {
	body := []byte("pretend this is openvpn-2.5.1.tar.xz")
	sum := sha256.Sum256(body)
	good := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	tests := []struct {
		name    string
		path    string
		sha     string
		wantErr bool
	}{
		{"matching checksum", "/file", good, false},
		{"wrong checksum", "/file", "00" + good[2:], true},
		{"http error", "/missing", good, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "openvpn.tar.xz")
			err := downloadVerified(context.Background(), srv.URL+tt.path, dest, tt.sha)

			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}

			_, statErr := os.Stat(dest)
			if tt.wantErr && statErr == nil {
				t.Fatal("file left behind after a failed download")
			}
			if !tt.wantErr && statErr != nil {
				t.Fatalf("file missing after a successful download: %v", statErr)
			}
		})
	}
}

func TestDownloadVerifiedRefusesExistingFile(t *testing.T) {
	// A pre-existing (possibly planted) file must not be reused or overwritten.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "openvpn.tar.xz")
	if err := os.WriteFile(dest, []byte("planted"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := downloadVerified(context.Background(), srv.URL, dest, "irrelevant"); err == nil {
		t.Fatal("expected an error for an existing destination file")
	}
}
