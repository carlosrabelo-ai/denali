package directory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"github.com/carlosrabelo/denali/server/server/internal/account"
)

const (
	syncTimeout         = 15 * time.Second
	syncPageSize uint32 = 200
)

// Sync fetches directory user accounts (optionally restricted to group) using paged LDAP search.
func (d *LDAP) Sync(ctx context.Context, group string) ([]Account, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, syncTimeout)
		defer cancel()
	}

	conn, err := d.open(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	baseDN := strings.TrimSpace(d.BaseDN)
	filter := "(&(objectCategory=person)(objectClass=user)(sAMAccountName=*))"

	trimmedGroup := strings.TrimSpace(group)
	if trimmedGroup != "" {
		groupDN := trimmedGroup
		if !strings.Contains(trimmedGroup, "=") {
			groupReq := ldap.NewSearchRequest(
				baseDN,
				ldap.ScopeWholeSubtree,
				ldap.NeverDerefAliases,
				1,
				0,
				false,
				fmt.Sprintf("(&(objectClass=group)(cn=%s))", ldap.EscapeFilter(trimmedGroup)),
				[]string{"dn"},
				nil,
			)
			groupRes, groupErr := conn.Search(groupReq)
			if groupErr != nil {
				return nil, groupErr
			}
			if len(groupRes.Entries) == 0 {
				return nil, fmt.Errorf("group %s not found", trimmedGroup)
			}
			groupDN = groupRes.Entries[0].DN
		}
		filter = fmt.Sprintf(
			"(&(objectCategory=person)(objectClass=user)(sAMAccountName=*)(memberOf=%s))",
			ldap.EscapeFilter(groupDN),
		)
	}

	paging := ldap.NewControlPaging(syncPageSize)
	var accounts []Account

	for {
		timeout, timeoutErr := requestTimeout(ctx, syncTimeout)
		if timeoutErr != nil {
			return nil, timeoutErr
		}
		conn.SetTimeout(timeout)

		req := ldap.NewSearchRequest(
			baseDN,
			ldap.ScopeWholeSubtree,
			ldap.NeverDerefAliases,
			0,
			0,
			false,
			filter,
			[]string{"sAMAccountName", "displayName", "userAccountControl", "memberOf"},
			[]ldap.Control{paging},
		)
		res, searchErr := conn.Search(req)
		if searchErr != nil {
			return nil, searchErr
		}

		for _, entry := range res.Entries {
			name := account.Name(entry.GetAttributeValue("sAMAccountName"))
			if name == "" {
				continue
			}
			accounts = append(accounts, Account{
				User:     name,
				Display:  strings.TrimSpace(entry.GetAttributeValue("displayName")),
				Disabled: disabled(entry.GetAttributeValue("userAccountControl")),
				Groups:   groupLabels(entry.GetAttributeValues("memberOf")),
			})
		}

		ctrl := ldap.FindControl(res.Controls, ldap.ControlTypePaging)
		if ctrl == nil {
			break
		}
		pc, ok := ctrl.(*ldap.ControlPaging)
		if !ok || len(pc.Cookie) == 0 {
			break
		}
		paging.SetCookie(pc.Cookie)
	}

	sortAccounts(accounts)
	return WithGroup(accounts, group), nil
}

// WithGroup returns a copy of items with the normalized CN label of group added to each account.
func WithGroup(items []Account, group string) []Account {
	label := cnLabel(group)
	out := make([]Account, len(items))
	for i, item := range items {
		groups := appendGroupLabel(item.Groups, label)
		out[i] = Account{
			User:     item.User,
			Display:  item.Display,
			Disabled: item.Disabled,
			Groups:   groups,
		}
	}
	return out
}

func appendGroupLabel(existing []string, extra string) []string {
	raw := make([]string, 0, len(existing)+1)
	raw = append(raw, existing...)
	if extra != "" {
		raw = append(raw, extra)
	}
	return uniqueSortedLabels(raw)
}

func groupLabels(dns []string) []string {
	if len(dns) == 0 {
		return nil
	}
	labels := make([]string, 0, len(dns))
	for _, dn := range dns {
		if label := cnLabel(dn); label != "" {
			labels = append(labels, label)
		}
	}
	return uniqueSortedLabels(labels)
}

func cnLabel(dn string) string {
	trimmed := strings.TrimSpace(dn)
	if trimmed == "" {
		return ""
	}
	parsed, err := ldap.ParseDN(trimmed)
	if err == nil && len(parsed.RDNs) > 0 && len(parsed.RDNs[0].Attributes) > 0 {
		attrs := parsed.RDNs[0].Attributes
		for _, attr := range attrs {
			if strings.EqualFold(attr.Type, "CN") && strings.TrimSpace(attr.Value) != "" {
				return strings.TrimSpace(attr.Value)
			}
		}
		if v := strings.TrimSpace(attrs[0].Value); v != "" {
			return v
		}
	}
	return trimmed
}

func uniqueSortedLabels(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Slice(out, func(i, j int) bool {
		li := strings.ToLower(out[i])
		lj := strings.ToLower(out[j])
		if li != lj {
			return li < lj
		}
		return out[i] < out[j]
	})
	return out
}
