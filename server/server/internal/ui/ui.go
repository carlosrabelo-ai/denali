// Package ui embeds shared web assets for the server HTML interfaces.
package ui

import (
	_ "embed"
	"html/template"
)

//go:embed theme.css
var theme string

// Style holds the shared stylesheet ready for inline rendering in HTML templates.
var Style = template.CSS(theme)
