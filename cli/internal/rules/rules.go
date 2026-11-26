// Package rules implements the evaluation rules of section 6 of docs/CONTRACT-FIX-TRACEABILITY.md.
package rules

import "strings"

const (
	Met          = "met"
	NotMet       = "not met"
	Undetermined = "undetermined"
)

// Fix logic of a report with several associations; any other value is "not declared".
const (
	All = "all"
	Any = "any"
)

// Association combines the three check results of one association.
func Association(history, patch, revert string) string {
	var trace string
	switch {
	case history == "verified" || patch == "original found" || patch == "complete, other identity":
		trace = Met
	case strings.HasPrefix(history, "impossible") || strings.HasPrefix(patch, "impossible"):
		trace = Undetermined
	default:
		trace = NotMet
	}
	var rev string
	switch {
	case revert == "none detected in analysed history" || revert == "revert detected, then reintroduced":
		rev = Met
	case strings.HasPrefix(revert, "impossible") || revert == "inverse without application":
		rev = Undetermined
	default:
		rev = NotMet
	}
	switch {
	case trace == Met && rev == Met:
		return Met
	case trace == NotMet || rev == NotMet:
		return NotMet
	}
	return Undetermined
}

// Report combines a report's association results under its fix logic ("all", "any", or "" when
// not declared).
func Report(logic string, results []string) string {
	switch {
	case len(results) == 0:
		return "undetermined: no change associated"
	case len(results) == 1:
		return results[0]
	case logic != All && logic != Any:
		return "undetermined: logic not declared"
	}
	met, notMet := 0, 0
	for _, r := range results {
		switch r {
		case Met:
			met++
		case NotMet:
			notMet++
		}
	}
	if logic == All {
		switch {
		case notMet > 0:
			return NotMet
		case met == len(results):
			return Met
		}
		return Undetermined
	}
	switch {
	case met > 0:
		return Met
	case notMet == len(results):
		return NotMet
	}
	return Undetermined
}
