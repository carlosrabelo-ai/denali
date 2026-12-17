package record

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

// Rule defines a page limit over a billing period ("day", "week", or "month").
type Rule struct {
	Pages  uint32 `json:"pages"`
	Period string `json:"period,omitempty"`
}

// QuotaFile stores global, per-group, and per-account page limits.
type QuotaFile struct {
	All      Rule            `json:"all"`
	Groups   map[string]Rule `json:"groups,omitempty"`
	Accounts map[string]Rule `json:"accounts,omitempty"`
}

// Quotas manages persisted page-limit rules in memory and on disk.
type Quotas struct {
	mu   sync.RWMutex
	path string
	file QuotaFile
}

// NormalizePeriod returns a supported quota period key, defaulting to "month".
func NormalizePeriod(period string) string {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "day":
		return "day"
	case "week":
		return "week"
	default:
		return "month"
	}
}

// Start returns the period start boundary containing now.
func Start(now time.Time, period string) time.Time {
	loc := now.Location()
	y, m, d := now.Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)

	switch NormalizePeriod(period) {
	case "day":
		return dayStart
	case "week":
		offset := (int(now.Weekday()) + 6) % 7
		return dayStart.AddDate(0, 0, -offset)
	default:
		return time.Date(y, m, 1, 0, 0, 0, 0, loc)
	}
}

// OpenQuotas loads quota rules from path, or starts empty if the file is absent.
func OpenQuotas(path string) (*Quotas, error) {
	var loaded QuotaFile
	if err := readJSON(path, &loaded); err != nil {
		return nil, err
	}
	return &Quotas{
		path: path,
		file: normalizeQuotaFile(loaded),
	}, nil
}

// Get returns a defensive copy of the current quota rules.
func (q *Quotas) Get() QuotaFile {
	q.mu.RLock()
	defer q.mu.RUnlock()

	return cloneQuotaFile(q.file)
}

// RuleFor resolves the effective rule for user and groups (Account > Group > Everyone).
func (q *Quotas) RuleFor(user string, groups ...string) (Rule, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	key := strings.ToLower(account.Name(user))
	if key != "" {
		if rule, ok := q.file.Accounts[key]; ok && rule.Pages > 0 {
			return rule, true
		}
	}

	var matched GroupRuleMatch
	for _, g := range groups {
		gKey := strings.ToLower(strings.TrimSpace(g))
		if gKey == "" {
			continue
		}
		if rule, ok := q.file.Groups[gKey]; ok && rule.Pages > 0 {
			if !matched.ok || rule.Pages < matched.rule.Pages {
				matched = GroupRuleMatch{rule: rule, ok: true}
			}
		}
	}
	if matched.ok {
		return matched.rule, true
	}

	if q.file.All.Pages > 0 {
		return q.file.All, true
	}
	return Rule{}, false
}

type GroupRuleMatch struct {
	rule Rule
	ok   bool
}

// SaveAll sets or clears (when Pages == 0) the default rule for everyone.
func (q *Quotas) SaveAll(rule Rule) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	next := cloneQuotaFile(q.file)
	if rule.Pages == 0 {
		next.All = Rule{}
	} else {
		next.All = Rule{Pages: rule.Pages, Period: NormalizePeriod(rule.Period)}
	}

	if err := writeJSON(q.path, next); err != nil {
		return err
	}
	q.file = next
	return nil
}

// SaveAccount sets or clears (when Pages == 0) an account-specific rule.
func (q *Quotas) SaveAccount(user string, rule Rule) error {
	key := strings.ToLower(account.Name(user))
	if key == "" {
		return errors.New("account name is required")
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	next := cloneQuotaFile(q.file)
	if rule.Pages == 0 {
		delete(next.Accounts, key)
	} else {
		if next.Accounts == nil {
			next.Accounts = make(map[string]Rule)
		}
		next.Accounts[key] = Rule{Pages: rule.Pages, Period: NormalizePeriod(rule.Period)}
	}

	if err := writeJSON(q.path, next); err != nil {
		return err
	}
	q.file = next
	return nil
}

// SaveGroup sets or clears (when Pages == 0) a group-specific rule.
func (q *Quotas) SaveGroup(group string, rule Rule) error {
	key := strings.ToLower(strings.TrimSpace(group))
	if key == "" {
		return errors.New("group name is required")
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	next := cloneQuotaFile(q.file)
	if rule.Pages == 0 {
		delete(next.Groups, key)
	} else {
		if next.Groups == nil {
			next.Groups = make(map[string]Rule)
		}
		next.Groups[key] = Rule{Pages: rule.Pages, Period: NormalizePeriod(rule.Period)}
	}

	if err := writeJSON(q.path, next); err != nil {
		return err
	}
	q.file = next
	return nil
}

func normalizeQuotaFile(in QuotaFile) QuotaFile {
	out := QuotaFile{}
	if in.All.Pages > 0 {
		out.All = Rule{Pages: in.All.Pages, Period: NormalizePeriod(in.All.Period)}
	}
	if len(in.Groups) > 0 {
		out.Groups = make(map[string]Rule, len(in.Groups))
		for k, r := range in.Groups {
			key := strings.ToLower(strings.TrimSpace(k))
			if key == "" || r.Pages == 0 {
				continue
			}
			out.Groups[key] = Rule{Pages: r.Pages, Period: NormalizePeriod(r.Period)}
		}
	}
	if len(in.Accounts) > 0 {
		out.Accounts = make(map[string]Rule, len(in.Accounts))
		for k, r := range in.Accounts {
			key := strings.ToLower(account.Name(k))
			if key == "" || r.Pages == 0 {
				continue
			}
			out.Accounts[key] = Rule{Pages: r.Pages, Period: NormalizePeriod(r.Period)}
		}
	}
	return out
}

func cloneQuotaFile(in QuotaFile) QuotaFile {
	out := QuotaFile{All: in.All}
	if len(in.Groups) > 0 {
		out.Groups = make(map[string]Rule, len(in.Groups))
		for k, v := range in.Groups {
			out.Groups[k] = v
		}
	}
	if len(in.Accounts) > 0 {
		out.Accounts = make(map[string]Rule, len(in.Accounts))
		for k, v := range in.Accounts {
			out.Accounts[k] = v
		}
	}
	return out
}
