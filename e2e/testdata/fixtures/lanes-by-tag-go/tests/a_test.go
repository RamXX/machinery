package tests

import (
	"os"
	"path/filepath"
	"testing"
)

// lane: e2e

// machinery:verifies inv:round-trip
func TestMarked(t *testing.T) {
	checkRoundTrip(t)
}

func checkRoundTrip(t *testing.T) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "sample")
	if err := os.WriteFile(file, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "sample" {
		t.Fatalf("read %q, want sample", got)
	}
}
