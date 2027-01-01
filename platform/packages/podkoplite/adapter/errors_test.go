package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestPublicError(t *testing.T) {
	for _, message := range []string{"Не удалось загрузить подписку", "Не удалось прочитать список серверов", "Требуется HTTPS"} {
		if publicError(errors.New(message)) != message {
			t.Fatal("safe message hidden")
		}
	}
	for _, err := range []error{
		nil,
		errors.New("https://user:private-password@example.invalid/feed"),
		fmt.Errorf("Не удалось загрузить подписку: %s", "private-password"),
		errors.New("Не удалось прочитать список серверов\nprivate-profile"),
	} {
		if publicError(err) != operationError {
			t.Fatal("unreviewed error exposed")
		}
	}
}
