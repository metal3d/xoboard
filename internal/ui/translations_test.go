package ui

import "github.com/metal3d/xoboard/internal/i18n"

// Tests assert English UI strings regardless of the developer's locale.
func init() {
	i18n.ForceEnglish = true
}
