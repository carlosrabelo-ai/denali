//go:build linux

package form

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const fieldSep = "\x1f"

//go:embed dialog.py
var dialogScript string

//go:embed status.py
var statusScript string

const gtkMessageScript = `import json, sys
try:
    import gi
    gi.require_version("Gtk", "3.0")
    from gi.repository import Gtk
    if not Gtk.init_check([])[0]:
        sys.exit(2)
except Exception:
    sys.exit(2)
data = json.load(sys.stdin)
mtype = Gtk.MessageType.ERROR if data.get("kind") == "error" else Gtk.MessageType.INFO
dlg = Gtk.MessageDialog(
    message_type=mtype,
    buttons=Gtk.ButtonsType.NONE,
    text=data.get("title") or "Denali",
)
dlg.format_secondary_text(data.get("text") or "")
dlg.add_button(data.get("ok") or "OK", Gtk.ResponseType.OK)
dlg.run()
dlg.destroy()
`

func parseValues(raw string) Values {
	trimmed := strings.TrimRight(raw, "\r\n")
	if trimmed == "" {
		return Values{}
	}
	parts := strings.SplitN(trimmed, fieldSep, 3)
	out := Values{}
	if len(parts) > 0 {
		out.Server = strings.TrimSpace(parts[0])
	}
	if len(parts) > 1 {
		out.User = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		out.Password = parts[2]
	}
	return out
}

func parseAction(raw string) string {
	switch strings.TrimSpace(raw) {
	case ActionStation:
		return ActionStation
	case ActionLeave:
		return ActionLeave
	default:
		return ""
	}
}

func runPython(script string, payload any) (string, int, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", -1, err
	}
	cmd := exec.Command("python3", "-c", script)
	cmd.Stdin = bytes.NewReader(encoded)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return stdout.String(), exitErr.ExitCode(), err
		}
		return stdout.String(), -1, err
	}
	return stdout.String(), 0, nil
}

func show(f Fields) (Values, bool, error) {
	out, code, err := runPython(dialogScript, f)
	switch {
	case err == nil:
		return parseValues(out), true, nil
	case code == 1:
		return Values{}, false, nil
	default:
		return showZenity(f)
	}
}

func showZenity(f Fields) (Values, bool, error) {
	args := []string{
		"--forms",
		"--separator=" + fieldSep,
		"--title=" + nonEmpty(f.Title, "Denali"),
	}
	if strings.TrimSpace(f.Text) != "" {
		args = append(args, "--text="+f.Text)
	}
	args = append(args,
		"--add-entry="+nonEmpty(f.Server, "Server"),
		"--add-entry="+nonEmpty(f.User, "User"),
	)
	if strings.TrimSpace(f.Password) != "" {
		args = append(args, "--add-password="+f.Password)
	}
	if strings.TrimSpace(f.OK) != "" {
		args = append(args, "--ok-label="+f.OK)
	}
	if strings.TrimSpace(f.Cancel) != "" {
		args = append(args, "--cancel-label="+f.Cancel)
	}

	out, err := exec.Command("zenity", args...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 5) {
			return Values{}, false, nil
		}
		return Values{}, false, err
	}
	return parseValues(string(out)), true, nil
}

func showStatus(s Status) (string, error) {
	out, code, err := runPython(statusScript, s)
	switch {
	case err == nil:
		return parseAction(out), nil
	case code == 1:
		return "", nil
	default:
		return showStatusZenity(s)
	}
}

func showStatusZenity(s Status) (string, error) {
	var body []string
	for _, item := range []string{s.Text, s.Online, s.User} {
		if strings.TrimSpace(item) != "" {
			body = append(body, item)
		}
	}
	if s.PagesLabel != "" || s.Pages != "" {
		body = append(body, strings.TrimSpace(s.PagesLabel+" "+s.Pages))
	}
	if s.LimitLabel != "" || s.Limit != "" {
		body = append(body, strings.TrimSpace(s.LimitLabel+" "+s.Limit))
	}
	if s.PrintsLabel != "" {
		body = append(body, s.PrintsLabel)
	}
	if len(s.Prints) == 0 && s.Empty != "" {
		body = append(body, s.Empty)
	}
	for _, line := range s.Prints {
		body = append(body, fmt.Sprintf("%s  %s (%s) %s", line.When, line.Document, line.Printer, line.Pages))
	}

	args := []string{
		"--info",
		"--no-wrap",
		"--title=" + nonEmpty(s.Title, "Denali"),
		"--text=" + strings.Join(body, "\n"),
		"--ok-label=" + nonEmpty(s.Close, "Close"),
	}
	if strings.TrimSpace(s.Station) != "" {
		args = append(args, "--extra-button="+s.Station)
	}
	if strings.TrimSpace(s.Leave) != "" {
		args = append(args, "--extra-button="+s.Leave)
	}

	out, err := exec.Command("zenity", args...).Output()
	choice := strings.TrimSpace(string(out))
	if choice != "" {
		switch choice {
		case strings.TrimSpace(s.Station):
			return ActionStation, nil
		case strings.TrimSpace(s.Leave):
			return ActionLeave, nil
		}
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 5) {
			return "", nil
		}
		return "", err
	}
	return "", nil
}

func alert(title, text string) error {
	return showMessage("error", title, text, "OK")
}

func notice(title, text, ok string) error {
	return showMessage("info", title, text, ok)
}

func showMessage(kind, title, text, ok string) error {
	flag := "--info"
	if kind == "error" {
		flag = "--error"
	}
	args := []string{
		flag,
		"--no-wrap",
		"--title=" + nonEmpty(title, "Denali"),
		"--text=" + text,
	}
	if strings.TrimSpace(ok) != "" {
		args = append(args, "--ok-label="+ok)
	}
	err := exec.Command("zenity", args...).Run()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 5) {
		return nil
	}
	payload := map[string]string{
		"kind":  kind,
		"title": nonEmpty(title, "Denali"),
		"text":  text,
		"ok":    nonEmpty(ok, "OK"),
	}
	if _, _, pyErr := runPython(gtkMessageScript, payload); pyErr == nil {
		return nil
	}
	return err
}

func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
