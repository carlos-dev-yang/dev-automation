package main

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/app"
	"os"
	"os/signal"
	"syscall"
)

func main() { os.Exit(run()) }
func run() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return app.RunCLI(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
}
