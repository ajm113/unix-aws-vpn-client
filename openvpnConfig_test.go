package main

import (
	"os"
	"testing"
)

func TestParseOpenVPNConfigSkipsComments(t *testing.T) {
	cfg, err := parseOpenVPNConfig([]byte(`client
#remote commented.example.com 1194
;proto tcp
remote cvpn-endpoint-123.prod.clientvpn.us-east-1.amazonaws.com 443
proto udp
`))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Host != "cvpn-endpoint-123.prod.clientvpn.us-east-1.amazonaws.com" || cfg.Port != 443 || cfg.Protocol != "udp" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestSaveOpenVPNAuthConfig(t *testing.T) {
	filename, err := saveOpenVPNAuthConfig(t.TempDir(), "CRV1::sid::secret")
	if err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "N/A\nCRV1::sid::secret\n" {
		t.Fatalf("content = %q", b)
	}

	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600 (file holds a credential)", info.Mode().Perm())
	}
}
