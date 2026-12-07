// Command gerrit works with a Gerrit server from the command line.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/mcshaman/gerrit-cli/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Execute(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
