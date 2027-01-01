package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExactRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sections.json")
	original := []byte("{\n  \"final\": \"direct\"\n}\n")

	if err := writePrivateBytes(path, original); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(original, got) {
		t.Fatal("original bytes changed")
	}
}
