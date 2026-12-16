// Package config parses the server process flags.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/demo"
	"github.com/carlosrabelo/denali/server/server/internal/paths"
)

// Config holds the runtime settings for one server process.
type Config struct {
	// Interval is how often the queue is read.
	Interval time.Duration
	// Service is the Windows service name passed to the Service Control Manager.
	Service string
	// LogPath is the file that receives log lines. "-" keeps stderr only.
	LogPath string
	// Listen is the release station and teacher-client address, host:port.
	Listen string
	// Admin is the administration address, host:port.
	Admin string
	// SettingsPath stores passwords, LDAP settings, and printer selection.
	SettingsPath string
	// Demo serves the sample queue from DemoPath instead of the system spooler.
	Demo bool
	// DemoPath is the demo.json file loaded when Demo is set.
	DemoPath string
}

// Parse reads args as the denali command line.
func Parse(args []string) (Config, error) {
	fs := flag.NewFlagSet("denali", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { writeUsage(fs) }

	interval := fs.Duration("interval", time.Second, "how often the queue is read")
	service := fs.String("service", "PrintControlAgent", "Windows service name")
	logPath := fs.String("log", defaultLogPath(), "log file, or - for stderr")
	listen := fs.String("listen", "127.0.0.1:8080", "station and client address")
	admin := fs.String("admin", "127.0.0.1:8081", "administration address")
	settingsPath := fs.String("settings", defaultSettingsPath(), "configuration file")

	demoOn, filtered := takeDemo(args)
	if err := fs.Parse(filtered); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	settingsSet, logSet := false, false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "settings":
			settingsSet = true
		case "log":
			logSet = true
		}
	})
	var demoPath string
	if demoOn {
		found, err := demo.Find("")
		if err != nil {
			return Config{}, err
		}
		demoPath = found
		demoDir := filepath.Join(filepath.Dir(found), "demo")
		dataDir := filepath.Join(demoDir, "data")
		logsDir := filepath.Join(demoDir, "logs")
		if !settingsSet {
			if err := os.MkdirAll(dataDir, 0o700); err != nil {
				return Config{}, err
			}
			*settingsPath = filepath.Join(dataDir, "denali-settings.json")
		}
		if !logSet {
			if err := os.MkdirAll(logsDir, 0o700); err != nil {
				return Config{}, err
			}
			*logPath = filepath.Join(logsDir, "denali.log")
		}
	}
	if *interval <= 0 {
		return Config{}, errors.New("the interval must be greater than zero")
	}
	if *service == "" {
		return Config{}, errors.New("set the service name with --service")
	}
	if err := checkListen("listen", *listen); err != nil {
		return Config{}, err
	}
	if err := checkListen("admin", *admin); err != nil {
		return Config{}, err
	}
	if *listen == *admin {
		return Config{}, errors.New("the station and the administration use different addresses")
	}
	return Config{
		Interval:     *interval,
		Service:      *service,
		LogPath:      *logPath,
		Listen:       *listen,
		Admin:        *admin,
		SettingsPath: *settingsPath,
		Demo:         demoOn,
		DemoPath:     demoPath,
	}, nil
}

func writeUsage(fs *flag.FlagSet) {
	fmt.Fprintf(fs.Output(), "Usage: denali [options]\n\n")
	fs.VisitAll(func(f *flag.Flag) {
		fmt.Fprintf(fs.Output(), "  --%s\n        %s (default %q)\n", f.Name, f.Usage, f.DefValue)
	})
}

func takeDemo(args []string) (bool, []string) {
	on := false
	out := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--demo" || arg == "-demo" {
			on = true
			continue
		}
		out = append(out, arg)
	}
	return on, out
}

func checkListen(name, addr string) error {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return fmt.Errorf("invalid --%s address: %w", name, err)
	}
	return nil
}

func defaultLogPath() string {
	return paths.Default().Log()
}

func defaultSettingsPath() string {
	return paths.Default().Settings()
}
