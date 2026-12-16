package main

import (
	"fmt"
	"log"
	"os"

	"github.com/carlosrabelo/denali/client/client/internal/config"
)

func main() {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "denali-client: %v\n", err)
		os.Exit(2)
	}
	if cfg.Demo {
		log.Printf("demo account %s on %s -> %s", cfg.User, cfg.Machine, cfg.Server)
		return
	}
	log.Printf("workstation %s ready", cfg.Machine)
}
