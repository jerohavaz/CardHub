package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: cardwise <serve|migrate|init>")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "serve":
		return runServe(ctx)
	case "migrate":
		return runMigrate(ctx)
	case "init":
		return runInit(ctx)
	default:
		return fmt.Errorf("unknown command %q; usage: cardwise <serve|migrate|init>", args[0])
	}
}
