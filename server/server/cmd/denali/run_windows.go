//go:build windows

package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/station"
)

func run(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return station.Run(ctx, cfg)
}
