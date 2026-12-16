// Package cups talks to a local CUPS server.
package cups

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// Runner executes a CUPS command.
type Runner interface {
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Exec runs commands on this machine.
type Exec struct{}

// Output runs name and returns combined output.
func (Exec) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}

// Look reports whether lpstat is installed.
func Look() error {
	if _, err := exec.LookPath("lpstat"); err != nil {
		return fmt.Errorf("CUPS is not available: %w", err)
	}
	return nil
}

// Queue is one CUPS printer.
type Queue struct {
	Name   string
	Runner Runner
}

func (q Queue) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	runner := q.Runner
	if runner == nil {
		runner = Exec{}
	}
	out, err := runner.Output(ctx, name, args...)
	if err != nil {
		text := strings.TrimSpace(string(out))
		if text == "" {
			return out, err
		}
		return out, fmt.Errorf("%s: %s", name, text)
	}
	return out, nil
}

// Jobs lists jobs waiting on the queue.
func (q Queue) Jobs(ctx context.Context) ([]job.Job, error) {
	out, err := q.run(ctx, "lpstat", "-l", "-W", "not-completed", "-o", q.Name)
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "no entries") || strings.Contains(low, "exit status 1") {
			return nil, nil
		}
		return nil, err
	}
	return ParseJobs(q.Name, string(out)), nil
}

// Hold asks CUPS to hold one job.
func (q Queue) Hold(ctx context.Context, id uint32) error {
	_, err := q.run(ctx, "lp", "-i", strconv.FormatUint(uint64(id), 10), "-H", "hold")
	return err
}

// Remove cancels one job.
func (q Queue) Remove(ctx context.Context, id uint32) error {
	_, err := q.run(ctx, "cancel", strconv.FormatUint(uint64(id), 10))
	return err
}

// Move sends a held job to another queue so CUPS applies that queue's driver.
func (q Queue) Move(ctx context.Context, id uint32, dest string) error {
	_, err := q.run(ctx, "lpmove", strconv.FormatUint(uint64(id), 10), dest)
	return err
}

// Printer describes one CUPS queue.
type Printer struct {
	Name   string
	Shared bool
}

// List returns the queues CUPS knows.
func List(ctx context.Context, runner Runner) ([]Printer, error) {
	q := Queue{Runner: runner}
	out, err := q.run(ctx, "lpstat", "-p")
	if err != nil {
		return nil, err
	}
	var items []Printer
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "printer" {
			continue
		}
		items = append(items, Printer{Name: fields[1], Shared: true})
	}
	return items, nil
}

// Ensure creates a shared queue that does not print by itself.
func Ensure(ctx context.Context, runner Runner, name string) error {
	q := Queue{Runner: runner}
	_, err := q.run(ctx, "lpadmin", "-p", name, "-E", "-v", "file:///dev/null", "-o", "printer-is-shared=true")
	if err != nil {
		return err
	}
	_, err = q.run(ctx, "cupsdisable", name)
	return err
}
