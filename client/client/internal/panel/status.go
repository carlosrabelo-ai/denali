package panel

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/carlosrabelo/denali/client/client/internal/form"
	"github.com/carlosrabelo/denali/client/client/internal/register"
)

const maxRecentPrints = 8

func statusView(server, user string, rep register.Report) form.Status {
	displayUser := strings.TrimSpace(rep.User)
	if displayUser == "" {
		displayUser = strings.TrimSpace(user)
	}

	online := phrase("online")
	if srv := strings.TrimSpace(server); srv != "" {
		online = fmt.Sprintf("%s: %s", online, srv)
	}

	limitText := phrase("none")
	if rep.Limit > 0 {
		limitText = fmt.Sprintf("%d / %s", rep.Limit, periodName(rep.Period))
	}

	count := len(rep.Prints)
	if count > maxRecentPrints {
		count = maxRecentPrints
	}
	lines := make([]form.Line, 0, count)
	for i := 0; i < count; i++ {
		item := rep.Prints[i]
		lines = append(lines, form.Line{
			When:     item.When,
			Document: item.Document,
			Printer:  item.Printer,
			Pages:    strconv.FormatUint(uint64(item.Pages), 10),
		})
	}

	return form.Status{
		Title:       "Denali",
		Text:        phrase("status"),
		Online:      online,
		User:        fmt.Sprintf("%s: %s", phrase("signed_in"), displayUser),
		PagesLabel:  phrase("pages"),
		Pages:       strconv.FormatUint(uint64(rep.Pages), 10),
		LimitLabel:  phrase("limit"),
		Limit:       limitText,
		PrintsLabel: phrase("prints"),
		Empty:       phrase("empty"),
		Prints:      lines,
		Station:     phrase("station"),
		Leave:       phrase("leave"),
		Close:       phrase("close"),
	}
}

func formatStatus(rep register.Report) string {
	var b strings.Builder

	if u := strings.TrimSpace(rep.User); u != "" {
		fmt.Fprintf(&b, "%s: %s\n", phrase("signed_in"), u)
	}
	fmt.Fprintf(&b, "%s: %d\n", phrase("pages"), rep.Pages)
	if rep.Limit > 0 {
		fmt.Fprintf(&b, "%s: %d (%s)\n", phrase("limit"), rep.Limit, periodName(rep.Period))
	} else {
		fmt.Fprintf(&b, "%s: %s\n", phrase("limit"), phrase("none"))
	}

	fmt.Fprintf(&b, "%s:\n", phrase("prints"))
	if len(rep.Prints) == 0 {
		b.WriteString(phrase("empty"))
		return b.String()
	}

	limit := len(rep.Prints)
	if limit > maxRecentPrints {
		limit = maxRecentPrints
	}
	for i := 0; i < limit; i++ {
		item := rep.Prints[i]
		fmt.Fprintf(&b, "- %s  %s (%s)  %d\n", item.When, item.Document, item.Printer, item.Pages)
	}
	return strings.TrimRight(b.String(), "\n")
}
