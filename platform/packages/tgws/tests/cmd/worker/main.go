package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	transport "zm/tgws/transport"
)

func main() {
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	if e := transport.Controller(ctx, os.Args[1]); e != nil {
		fmt.Fprintln(os.Stderr, "Telegram capture failed:", e)
		os.Exit(1)
	}
}
