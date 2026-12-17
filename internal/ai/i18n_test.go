package ai

import "github.com/metal3d/xoboard/internal/i18n"

// Tests assert English error and prompt strings regardless of the host locale.
func init() {
	i18n.ForceEnglish = true
}
