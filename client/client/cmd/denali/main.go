package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/carlosrabelo/denali/client/client/internal/config"
	"github.com/carlosrabelo/denali/client/client/internal/panel"
)

func main() {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "denali-client: %v\n", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := panel.Run(ctx, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "denali-client: %v\n", err)
		os.Exit(1)
	}
}
