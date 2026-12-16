// Package i18n loads embedded English and Brazilian Portuguese UI catalogs.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed en.json pt.json
var files embed.FS

var catalogs map[string]map[string]string

func init() {
	catalogs = map[string]map[string]string{
		"en": mustLoad("en.json"),
		"pt": mustLoad("pt.json"),
	}
}

func mustLoad(name string) map[string]string {
	raw, err := files.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("read embedded catalog %s: %v", name, err))
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("parse embedded catalog %s: %v", name, err))
	}
	return out
}

// Normalize maps a language tag to "pt" or defaults to "en".
func Normalize(lang string) string {
	low := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(low, "pt") {
		return "pt"
	}
	return "en"
}

// T looks up key in the catalog matching lang, falling back to English and then
// returning key unchanged if absent.
func T(lang, key string) string {
	code := Normalize(lang)
	if val, ok := catalogs[code][key]; ok && val != "" {
		return val
	}
	if val, ok := catalogs["en"][key]; ok && val != "" {
		return val
	}
	return key
}
