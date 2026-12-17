package i18n

import (
	"sort"
	"testing"
)

func TestFallbackToEnglish(t *testing.T) {
	if got := Normalize("pt-BR"); got != "pt" {
		t.Fatalf("Normalize(pt-BR) = %q, want pt", got)
	}
	if got := Normalize(" PT "); got != "pt" {
		t.Fatalf("Normalize( PT ) = %q, want pt", got)
	}
	if got := Normalize("fr"); got != "en" {
		t.Fatalf("Normalize(fr) = %q, want en", got)
	}
	if got := Normalize(""); got != "en" {
		t.Fatalf("Normalize(empty) = %q, want en", got)
	}

	if got := T("pt-BR", "action.release"); got != "Liberar" {
		t.Fatalf("T(pt-BR, action.release) = %q, want Liberar", got)
	}
	if got := T("es", "action.release"); got != "Release" {
		t.Fatalf("T(es, action.release) = %q, want Release", got)
	}
	if got := T("pt", "missing.key"); got != "missing.key" {
		t.Fatalf("T(pt, missing.key) = %q, want missing.key", got)
	}
}

func TestCatalogsMatch(t *testing.T) {
	en := catalogs["en"]
	pt := catalogs["pt"]

	if len(en) == 0 {
		t.Fatal("en catalog is empty")
	}

	keys := make([]string, 0, len(en))
	for k := range en {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		if en[k] == "" {
			t.Fatalf("en[%q] is empty", k)
		}
		if _, ok := pt[k]; !ok {
			t.Fatalf("pt catalog missing key %q", k)
		}
		if pt[k] == "" {
			t.Fatalf("pt[%q] is empty", k)
		}
	}

	for k := range pt {
		if _, ok := en[k]; !ok {
			t.Fatalf("en catalog missing key %q present in pt", k)
		}
	}
}

func TestReasonKeys(t *testing.T) {
	reasons := []string{
		"reason.blocked",
		"reason.unsynced",
		"reason.missing",
		"reason.disabled",
		"reason.quota",
	}
	for _, lang := range []string{"en", "pt"} {
		for _, key := range reasons {
			if got := T(lang, key); got == "" || got == key {
				t.Fatalf("T(%q, %q) = %q, want translated label", lang, key, got)
			}
		}
	}
}

func TestDirectoryAndUsersKeys(t *testing.T) {
	keys := []string{
		"page.directory",
		"page.users",
		"station.own",
		"login.user",
		"login.directory_lead",
		"login.admin_lead",
		"login.bad_directory",
		"col.display",
		"col.state",
		"state.enabled",
		"state.disabled",
		"directory.title",
		"directory.lead",
		"directory.status",
		"directory.badge_ok",
		"directory.badge_down",
		"directory.badge_demo",
		"directory.badge_missing",
		"directory.sync_title",
		"directory.sync_ok",
		"directory.sync_failed",
		"directory.sync_never",
		"directory.sync_at",
		"directory.sync_enabled",
		"directory.sync_now",
		"directory.url",
		"directory.base",
		"directory.bind",
		"directory.password",
		"directory.password_stored",
		"directory.domain",
		"directory.group",
		"directory.sync_minutes",
		"directory.save",
		"users.title",
		"users.lead",
		"users.synced",
		"users.empty_synced",
		"users.block",
		"users.unblock",
		"users.block_title",
		"users.block_user",
		"users.block_submit",
		"users.blocked_title",
		"users.empty_blocked",
		"users.admins_title",
		"users.admins_lead",
		"users.admins_user",
		"users.admins_add",
		"users.admins_remove",
		"users.empty_admins",
		"notice.directory",
		"notice.blocked",
		"notice.unblocked",
		"notice.sync",
		"notice.administrator",
		"notice.administrator_removed",
	}
	for _, lang := range []string{"en", "pt"} {
		for _, key := range keys {
			if got := T(lang, key); got == "" || got == key {
				t.Fatalf("T(%q, %q) = %q, want translated label", lang, key, got)
			}
		}
	}
}

func TestUsageRecordQuotaKeys(t *testing.T) {
	keys := []string{
		"nav.usage",
		"page.record",
		"period.day",
		"period.week",
		"period.month",
		"period.day_label",
		"period.week_label",
		"period.month_label",
		"usage.title",
		"usage.lead",
		"usage.account",
		"usage.pages",
		"usage.limit",
		"usage.no_limit",
		"usage.period",
		"usage.history",
		"usage.empty",
		"usage.shared",
		"col.when",
		"col.printer",
		"col.file",
		"users.used",
		"users.quota_title",
		"users.quota_lead",
		"users.quota_scope",
		"users.quota_all",
		"users.quota_group",
		"users.quota_account",
		"users.quota_target",
		"users.quota_pages",
		"users.quota_period",
		"users.quota_save",
		"record.title",
		"record.lead",
		"record.user",
		"record.from",
		"record.to",
		"record.filter",
		"record.csv",
		"record.download",
		"record.expired",
		"record.empty",
		"access.record",
		"access.keep",
		"access.days",
		"notice.quota",
		"notice.quota_left",
		"notice.quota_saved",
	}
	for _, lang := range []string{"en", "pt"} {
		for _, key := range keys {
			if got := T(lang, key); got == "" || got == key {
				t.Fatalf("T(%q, %q) = %q, want translated label", lang, key, got)
			}
		}
	}
}

func TestSessionKeys(t *testing.T) {
	keys := []string{
		"col.origin",
		"origin.domain",
		"origin.wifi",
		"users.sessions_title",
		"users.sessions_lead",
		"users.sessions_end",
		"users.sessions_empty",
		"notice.session",
	}
	for _, lang := range []string{"en", "pt"} {
		for _, key := range keys {
			if got := T(lang, key); got == "" || got == key {
				t.Fatalf("T(%q, %q) = %q, want translated label", lang, key, got)
			}
		}
	}
}
