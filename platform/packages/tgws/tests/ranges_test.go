package transport

import (
	"slices"
	"testing"
)

func TestOriginalWorkerRanges(t *testing.T) {
	if !slices.Equal(telegramNetworks(), fromRust(t).networks) {
		t.Fatal("worker diverged from pinned original Rust ranges")
	}
	first := telegramNetworks()
	first[0] = first[1]
	if slices.Equal(first, telegramNetworks()) {
		t.Fatal("caller modified shared range state")
	}
}
