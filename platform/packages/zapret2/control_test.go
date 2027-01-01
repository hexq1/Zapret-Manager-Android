package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestEditorErrorBoundary(t *testing.T) {
	for _, err := range []error{stale, invalid, noEnabledBlocks, rejectedParameters} {
		if publicEditorError(err) != err.Error() {
			t.Fatal("original message hidden")
		}
	}
	for _, err := range []error{
		&os.PathError{Op: "open", Path: "/private/password/config", Err: syscall.EACCES},
		&os.PathError{Op: "exec", Path: "/private/password/engine", Err: syscall.ENOENT},
		&os.PathError{Op: "write", Path: "/private/password/state", Err: syscall.ENOSPC},
		errors.New("https://user:password@example.invalid"),
		fmt.Errorf("wrapped password: %w", context.DeadlineExceeded),
	} {
		message := publicEditorError(err)
		if strings.Contains(message, "password") || strings.Contains(message, "/private") || strings.Contains(message, "https://") {
			t.Fatal("private detail exposed")
		}
	}
	if publicEditorError(os.ErrNotExist) == rejectedParameters.Error() {
		t.Fatal("missing binary called parameter rejection")
	}
	if !strings.Contains(publicEditorError(context.DeadlineExceeded), "время ожидания") {
		t.Fatal("timeout misreported")
	}
}
