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
