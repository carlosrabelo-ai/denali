package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/logging"
)

func main() {
	os.Exit(runMain())
}

func runMain() int {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintf(os.Stderr, "denali: %v\n", err)
		return 2
	}
	closer, err := logging.Setup(cfg.LogPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "denali: %v\n", err)
		return 1
	}
	defer closer.Close()

	if err := run(cfg); err != nil {
		log.Printf("denali: %v", err)
		return 1
	}
	return 0
}
