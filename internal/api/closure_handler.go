package api

import (
	"fmt"
	"net/url"
	"strings"
)

type ClosureFilter struct {
	RunwayID string
	State    string
	OwnerID  string
}

func ParseClosureFilter(values url.Values) (ClosureFilter, error) {
	filter := ClosureFilter{
		RunwayID: strings.ToUpper(strings.TrimSpace(values.Get("runway_id"))),
		State:    strings.ToLower(strings.TrimSpace(values.Get("state"))),
		OwnerID:  strings.TrimSpace(values.Get("owner_id")),
	}
	if filter.State != "" {
		switch filter.State {
		case "closing", "closed", "inspecting", "reopening", "open":
		default:
			return ClosureFilter{}, fmt.Errorf("unsupported closure state filter")
		}
	}
	return filter, nil
}

func PageBounds(values url.Values, defaultLimit, maximum int) (offset, limit int) {
	limit = defaultLimit
	if limit <= 0 {
		limit = 50
	}
	if maximum <= 0 {
		maximum = 200
	}
	if parsed := parsePositive(values.Get("limit")); parsed > 0 {
		limit = parsed
	}
	if limit > maximum {
		limit = maximum
	}
	offset = parsePositive(values.Get("offset"))
	return offset, limit
}

func parsePositive(value string) int {
	result := 0
	for _, r := range strings.TrimSpace(value) {
		if r < '0' || r > '9' {
			return 0
		}
		result = result*10 + int(r-'0')
	}
	return result
}
