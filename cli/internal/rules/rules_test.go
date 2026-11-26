package rules

import (
	"strings"
	"testing"

	"github.com/kindware-dev/planish-cli/cli/internal/contract"
)

func TestAssociationCases(t *testing.T) {
	rows, err := contract.Table("## 6.", "Case", "History", "Patch", "Revert", "Association")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if got := Association(r[1], r[2], r[3]); got != r[4] {
			t.Errorf("%s: got %q, contract says %q", r[0], got, r[4])
		}
	}
}

func TestReportCases(t *testing.T) {
	rows, err := contract.Table("## 6.", "Case", "Logic", "Associations", "Report")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		var results []string
		if r[2] != "none" {
			results = strings.Split(r[2], ", ")
		}
		logic := r[1]
		if logic == "not declared" {
			logic = ""
		}
		if got := Report(logic, results); got != r[3] {
			t.Errorf("%s: got %q, contract says %q", r[0], got, r[3])
		}
	}
}
