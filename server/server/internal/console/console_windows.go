//go:build windows

// Package console runs the server interactively on a Windows console.
package console

import (
	"context"
	"log"
	"os"
	"os/signal"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/station"
)

// Run runs the station in foreground console mode until Ctrl+C is pressed.
func Run(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	log.Printf("console mode (Ctrl+C to stop)")
	return station.Run(ctx, cfg)
}
