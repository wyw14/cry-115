package model

import (
	"fmt"
	"strings"
	"unicode"
)

func NormalizeRunwayID(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, "RWY-")
	value = strings.TrimPrefix(value, "RUNWAY-")
	return value
}

func ValidateRunwayID(value string) error {
	value = NormalizeRunwayID(value)
	if len(value) < 2 || len(value) > 3 {
		return fmt.Errorf("invalid runway identifier")
	}
	for _, r := range value {
		if !unicode.IsDigit(r) && r != 'L' && r != 'R' && r != 'C' {
			return fmt.Errorf("invalid runway identifier")
		}
	}
	return nil
}

func NormalizeEnd(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func ValidatePercent(value int) error {
	if value < 0 || value > 100 {
		return fmt.Errorf("percentage must be between 0 and 100")
	}
	return nil
}

func CloneStrings(values []string) []string {
	result := make([]string, len(values))
	copy(result, values)
	return result
}
