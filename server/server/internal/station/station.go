// Package station wires configuration, settings persistence, spool queues,
// and the polling hold agent into the server lifecycle.
package station

import (
	"context"
	"log"
	"path/filepath"

	"github.com/carlosrabelo/denali/server/server/internal/agent"
	"github.com/carlosrabelo/denali/server/server/internal/config"
	"github.com/carlosrabelo/denali/server/server/internal/demo"
	"github.com/carlosrabelo/denali/server/server/internal/notify"
	"github.com/carlosrabelo/denali/server/server/internal/paths"
	"github.com/carlosrabelo/denali/server/server/internal/settings"
	"github.com/carlosrabelo/denali/server/server/internal/spool"
)

// Run loads settings, opens the active virtual print queue, and runs the hold
// polling agent until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config) error {
	var sample demo.File
	if cfg.Demo {
		var err error
		sample, err = demo.Load(cfg.DemoPath)
		if err != nil {
			return err
		}
	}

	roots := resolveRoots(cfg)
	settingsPath := cfg.SettingsPath
	if settingsPath == "" {
		settingsPath = roots.Settings()
	}

	live, err := settings.Open(settingsPath)
	if err != nil {
		return err
	}

	cur := live.Get()
	changed := cur.ApplyInitial()
	if cfg.Demo {
		if cur.Virtual == "" && sample.Virtual != "" {
			cur.Virtual = sample.Virtual
			changed = true
		}
		if cur.Real == "" && sample.Real != "" {
			cur.Real = sample.Real
			changed = true
		}
	}
	if changed {
		if err := live.Save(cur); err != nil {
			return err
		}
	}

	var name string
	var initial spool.Queue
	switch {
	case cfg.Demo:
		name = cur.Virtual
		initial = spool.NewMemory(sample.QueueJobs()...)
	case cur.Virtual == "":
		initial = spool.Idle{}
	default:
		name = cur.Virtual
		opened, err := spool.Open(name)
		if err != nil {
			return err
		}
		initial = opened
	}

	var ag *agent.Agent
	queue := spool.NewFollow(
		name,
		initial,
		cfg.Demo,
		func() string { return live.Get().Virtual },
		spool.Open,
		func(string) {
			if ag != nil {
				ag.Reset()
			}
		},
	)
	defer queue.Close()

	if name == "" {
		log.Printf("no queue selected")
	} else {
		log.Printf("watching queue %s", name)
	}

	ag = agent.New(queue, notify.Log{}, cfg.Interval)
	return ag.Run(ctx)
}

func resolveRoots(cfg config.Config) paths.Roots {
	def := paths.Default()
	if cfg.SettingsPath == "" || filepath.Clean(cfg.SettingsPath) == filepath.Clean(def.Settings()) {
		return def
	}
	dir := filepath.Dir(cfg.SettingsPath)
	return paths.Roots{Config: dir, Data: dir}
}
