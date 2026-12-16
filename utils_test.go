package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestShellJoinRoundTrip(t *testing.T) {
	// Each argument must reach the program as exactly one literal word, even
	// when it contains spaces, quotes or shell syntax.
	args := []string{
		"plain",
		"with space",
		"it's",
		"udp; touch /tmp/pwned",
		"$(id)",
		"`id`",
		"a\"b",
		"",
	}

	out, err := exec.Command("/bin/sh", "-c", "printf '%s\\0' "+shellJoin(args)).Output()
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	start := 0
	for i, b := range out {
		if b == 0 {
			got = append(got, string(out[start:i]))
			start = i + 1
		}
	}

	if !reflect.DeepEqual(got, args) {
		t.Fatalf("got %q, want %q", got, args)
	}
}

func TestCopyFileSetsPermissions(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dest := filepath.Join(dir, "dest")

	if err := os.WriteFile(src, []byte("binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	// An existing world-writable destination must be tightened, not kept.
	if err := os.WriteFile(dest, []byte("old"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dest, 0o666); err != nil {
		t.Fatal(err)
	}

	if err := copyFile(src, dest, 0o755); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, want 0755", info.Mode().Perm())
	}
	if b, _ := os.ReadFile(dest); string(b) != "binary" {
		t.Fatalf("content = %q", b)
	}
}
