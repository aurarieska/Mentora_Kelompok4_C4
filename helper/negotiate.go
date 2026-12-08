package helper

import (
	"strconv"
	"strings"
)

const (
	FormatJSON = "json"
	FormatCSV  = "csv"
)

// NegotiateFormat memilih format respons berdasarkan header Accept.
// Mendukung application/json (termasuk */* atau header kosong) dan text/csv.
// Header Accept lainnya menghasilkan 406 NOT_ACCEPTABLE (MD §3.4 poin 5).
func NegotiateFormat(acceptHeader string) (string, error) {
	trimmed := strings.TrimSpace(acceptHeader)
	if trimmed == "" {
		return FormatJSON, nil
	}

	bestFormat := ""
	bestQ := -1.0

	for _, part := range strings.Split(trimmed, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}

		segments := strings.Split(item, ";")
		mediaType := strings.ToLower(strings.TrimSpace(segments[0]))
		q := 1.0

		for _, param := range segments[1:] {
			kv := strings.SplitN(strings.TrimSpace(param), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "q") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64); err == nil {
					q = parsed
				}
			}
		}

		if q <= 0 {
			continue
		}

		var candidate string
		switch mediaType {
		case "application/json", "application/*", "*/*":
			candidate = FormatJSON
		case "text/csv":
			candidate = FormatCSV
		default:
			continue
		}

		if q > bestQ {
			bestQ = q
			bestFormat = candidate
		}
	}

	if bestFormat == "" {
		return "", NotAcceptable("format Accept tidak didukung, gunakan application/json atau text/csv")
	}
	return bestFormat, nil
}
