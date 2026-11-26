// Package contract reads the expected results of docs/CONTRACT-FIX-TRACEABILITY.md, so that tests
// compare with the contract itself rather than with a copy of it.
package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Path is the contract in this repository.
func Path() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "CONTRACT-FIX-TRACEABILITY.md")
}

func cells(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// Table returns the rows of the table, in the section whose heading starts with section (such as
// "## 7."), whose header starts with the given cells.
func Table(section string, header ...string) ([][]string, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		return nil, err
	}
	var rows [][]string
	in, inTable, found := false, false, false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "## ") {
			in = strings.HasPrefix(line, section)
			inTable = false
			continue
		}
		if !in {
			continue
		}
		if !strings.HasPrefix(line, "|") {
			inTable = false
			continue
		}
		c := cells(line)
		if !inTable {
			match := len(c) >= len(header)
			for i := 0; match && i < len(header); i++ {
				match = c[i] == header[i]
			}
			if match {
				inTable, found = true, true
			}
			continue
		}
		if strings.HasPrefix(c[0], "---") {
			continue
		}
		rows = append(rows, c)
	}
	if !found || len(rows) == 0 {
		return nil, fmt.Errorf("no table %v in section %q of %s", header, section, Path())
	}
	return rows, nil
}
