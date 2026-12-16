package cups

import (
	"strconv"
	"strings"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

// ParseJobs reads `lpstat -l -o` output.
func ParseJobs(printer, text string) []job.Job {
	var items []job.Job
	var current *job.Job
	flush := func() {
		if current != nil {
			items = append(items, *current)
			current = nil
		}
	}
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			flush()
			id := jobID(printer, trim)
			if id == 0 {
				continue
			}
			current = &job.Job{ID: id, Printer: printer, Status: job.StatusPaused}
			continue
		}
		if current == nil {
			continue
		}
		key, value, ok := strings.Cut(trim, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"`)
		switch key {
		case "job-name":
			current.Document = value
		case "job-originating-user-name":
			current.User = value
		case "job-originating-host-name":
			current.Machine = value
		case "job-media-sheets", "job-impressions":
			n, _ := strconv.ParseUint(value, 10, 32)
			if current.TotalPages == 0 {
				current.TotalPages = uint32(n)
			}
		case "job-state":
			if value == "5" || strings.Contains(strings.ToLower(value), "processing") {
				current.Status = job.StatusSpooling
			}
		}
	}
	flush()
	return items
}

func jobID(printer, header string) uint32 {
	fields := strings.Fields(header)
	if len(fields) == 0 {
		return 0
	}
	token := fields[0]
	if !strings.HasPrefix(token, printer+"-") && !strings.Contains(token, "-") {
		return 0
	}
	part := token[strings.LastIndex(token, "-")+1:]
	n, err := strconv.ParseUint(part, 10, 32)
	if err != nil {
		return 0
	}
	return uint32(n)
}
