// Package run manages workstation registration, periodic renewal, and held-job notices.
package run

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/client/client/internal/config"
	"github.com/carlosrabelo/denali/client/client/internal/identity"
	"github.com/carlosrabelo/denali/client/client/internal/register"
)

const logoutTimeout = 3 * time.Second

// Run registers the workstation session, renews it on Interval, and notifies on held jobs.
func Run(ctx context.Context, cfg config.Config) error {
	user := strings.TrimSpace(cfg.User)
	if user == "" {
		current, err := identity.Current()
		if err != nil {
			return err
		}
		user = strings.TrimSpace(current)
	}

	machine := strings.TrimSpace(cfg.Machine)
	if machine == "" {
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		machine = strings.TrimSpace(host)
		if machine == "" {
			return errors.New("machine name is empty")
		}
	}

	interval := cfg.Interval
	if interval <= 0 {
		interval = time.Minute
	}

	wifi := cfg.WiFi || !identity.Joined()
	password := cfg.Password
	if wifi && password == "" {
		if !register.Reachable(ctx, cfg.Server) {
			return errors.New("server did not answer")
		}
		read, err := readPassword(user)
		if err != nil {
			return err
		}
		password = read
	}

	client := register.Client{Base: cfg.Server}
	token, err := once(ctx, client, wifi, user, password, machine)
	if err != nil {
		return err
	}
	client.Token = token

	if !cfg.Report && cfg.Ready != nil {
		cfg.Ready(client)
	}

	if cfg.Report {
		rep, repErr := client.Usage(ctx)
		logout(client)
		if repErr != nil {
			return repErr
		}
		printReport(rep)
		return nil
	}

	log.Printf("session registered for %s on %s", user, machine)

	seen := make(map[uint32]bool)
	pollHeld(ctx, client, seen, cfg.Notice)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logout(client)
			return nil
		case <-ticker.C:
			if err := client.Online(ctx); err != nil {
				if !strings.Contains(err.Error(), "returned 401") {
					log.Printf("renew session: %v", err)
					continue
				}
				client.Token = ""
				nextToken, reErr := once(ctx, client, wifi, user, password, machine)
				if reErr != nil {
					log.Printf("renew session: %v", reErr)
					continue
				}
				client.Token = nextToken
				if cfg.Ready != nil {
					cfg.Ready(client)
				}
			}
			pollHeld(ctx, client, seen, cfg.Notice)
		}
	}
}

func once(ctx context.Context, client register.Client, wifi bool, user, password, machine string) (string, error) {
	if wifi {
		return client.WiFi(ctx, user, password, machine)
	}
	return client.Domain(ctx, user, machine)
}

func pollHeld(ctx context.Context, client register.Client, seen map[uint32]bool, notice func([]register.Hold)) {
	if notice == nil {
		return
	}
	items, err := client.Held(ctx)
	if err != nil {
		return
	}

	active := make(map[uint32]bool, len(items))
	var fresh []register.Hold
	for _, item := range items {
		active[item.ID] = true
		if !seen[item.ID] {
			seen[item.ID] = true
			fresh = append(fresh, item)
		}
	}
	for id := range seen {
		if !active[id] {
			delete(seen, id)
		}
	}
	if len(fresh) > 0 {
		go notice(fresh)
	}
}

func logout(client register.Client) {
	if strings.TrimSpace(client.Token) == "" {
		return
	}
	outCtx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
	defer cancel()
	_ = client.Logout(outCtx)
}

func readPassword(user string) (string, error) {
	lang := strings.ToLower(strings.TrimSpace(os.Getenv("LANG")))
	prompt := fmt.Sprintf("Password for %s:", user)
	if strings.HasPrefix(lang, "pt") {
		prompt = fmt.Sprintf("Senha de %s:", user)
	}
	fmt.Fprintf(os.Stderr, "%s ", prompt)

	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	password := strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(password) == "" {
		return "", errors.New("empty password")
	}
	return password, nil
}

func printReport(rep register.Report) {
	if rep.Limit > 0 {
		fmt.Printf("%s: %d / %d (%s)\n", rep.User, rep.Pages, rep.Limit, rep.Period)
	} else {
		fmt.Printf("%s: %d (%s)\n", rep.User, rep.Pages, rep.Period)
	}
	for _, line := range rep.Prints {
		fmt.Printf("%s  %s  %d  %s\n", line.When, line.Document, line.Pages, line.Printer)
	}
}
