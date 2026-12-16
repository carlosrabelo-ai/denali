//go:build windows

package main

import (
	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/console"
	"github.com/carlosrabelo/denali/server/server/internal/service"
	"golang.org/x/sys/windows/svc"
)

func run(cfg config.Config) error {
	isService, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if isService {
		return service.Run(cfg)
	}
	return console.Run(cfg)
}
