package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/demo"
	"github.com/carlosrabelo/denali/server/server/internal/logging"
)

func main() {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "denali: %v\n", err)
		os.Exit(2)
	}
	closer, err := logging.Setup(cfg.LogPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "denali: %v\n", err)
		os.Exit(1)
	}
	defer closer.Close()
	if cfg.Demo {
		sample, err := demo.Load(cfg.DemoPath)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("demo queue %s -> %s from %s", sample.Virtual, sample.Real, cfg.DemoPath)
	}
	log.Printf("station at http://%s | administration at http://%s", cfg.Listen, cfg.Admin)
}
