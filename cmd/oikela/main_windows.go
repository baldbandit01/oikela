package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if len(os.Args) < 2 || os.Args[1] != "enroll" {
		fmt.Fprintln(os.Stderr, "usage: oikela-enroll.exe enroll --binary LINUX_AMD64_BINARY")
		os.Exit(1)
	}
	if err := runControllerEnrollment(ctx, os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "oikela:", err)
		os.Exit(1)
	}
}
