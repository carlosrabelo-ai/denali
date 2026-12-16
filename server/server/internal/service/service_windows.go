//go:build windows

// Package service integrates the server with the Windows Service Control Manager.
package service

import (
	"context"
	"log"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/station"
	"golang.org/x/sys/windows/svc"
)

type handler struct {
	cfg config.Config
}

// Run registers and executes the Windows service loop for cfg.Service.
func Run(cfg config.Config) error {
	return svc.Run(cfg.Service, &handler{cfg: cfg})
}

func (h *handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- station.Run(ctx, h.cfg)
	}()

	status <- svc.Status{
		State:   svc.Running,
		Accepts: svc.AcceptStop | svc.AcceptShutdown,
	}

	for {
		select {
		case err := <-done:
			status <- svc.Status{State: svc.StopPending}
			if err != nil {
				log.Printf("service stopped with error: %v", err)
				return false, 1
			}
			return false, 0
		case req := <-requests:
			switch req.Cmd {
			case svc.Interrogate:
				status <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				if err := <-done; err != nil {
					log.Printf("service shutdown error: %v", err)
					return false, 1
				}
				return false, 0
			}
		}
	}
}
