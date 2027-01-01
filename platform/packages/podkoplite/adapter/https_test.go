package main

import (
	"bytes"
	"os"
	"testing"
)

// Explicit network test against a public license, never a personal feed.
func TestPublicHTTPS(t *testing.T) {
	if os.Getenv("ZM_TEST_PUBLIC_HTTPS") != "1" {
		t.Skip("Set ZM_TEST_PUBLIC_HTTPS=1 for the public HTTPS test")
	}
	body, err := download(t.Context(), "https://raw.githubusercontent.com/StressOzz/Zapret-Manager/40d5936d08ad9efbd8708775a632dfe49b1167fc/LICENSE", "podkop")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte("Apache License")) {
		t.Fatal("unexpected public license response")
	}
}
