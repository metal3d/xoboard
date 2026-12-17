package ui

import (
	"math"
	"strconv"
	"strings"
)

// scaleFromValue converts the value returned by the desktop settings portal.
func scaleFromValue(value any) (float64, bool) {
	var factor float64
	switch typed := value.(type) {
	case float64:
		factor = typed
	case float32:
		factor = float64(typed)
	case int:
		factor = float64(typed)
	case int32:
		factor = float64(typed)
	case uint32:
		factor = float64(typed)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, false
		}
		factor = parsed
	default:
		return 0, false
	}
	if factor < 0.5 || factor > 4 {
		return 0, false
	}
	return factor, true
}

func scaleEnvValue(factor float64) string {
	value := strconv.FormatFloat(factor, 'f', 2, 64)
	value = strings.TrimRight(value, "0")
	return strings.TrimRight(value, ".")
}

func nearlyEqualScale(a, b float64) bool {
	return math.Abs(a-b) < 0.01
}
