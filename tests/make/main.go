// Command make writes tests/cases/*.json: go run ./tests/make <dir> writes cases/<file> under dir (go run
// ./tests/make tests from the repository root to update them).
//
// Every expected result comes from the reference implementation in ref.go, written from contract/openapi.yaml
// without the implementation (launchpad gears/README.md section 2.4): every case is source reference. The
// conversions of the D1 Gears (units and dates) come from the factors of CLDR 48's units.xml and the era tables
// of the Japanese and Minguo calendars, written out in ref2.go; Gregorian dates from Go's time.Parse.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
)

type m = map[string]any

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tests/make <dir>")
		os.Exit(2)
	}
	root, err := os.OpenRoot(os.Args[1])
	if err == nil {
		err = root.MkdirAll("cases", 0o750)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for name, f := range map[string]m{
		"detectLayout.json":     {"operation": "detectLayout", "cases": layoutCases()},
		"profileColumns.json":   {"operation": "profileColumns", "cases": profileCases()},
		"validateRows.json":     {"operation": "validateRows", "cases": validateCases()},
		"mapTable.json":         {"operation": "mapTable", "cases": mapCases()},
		"normalizeColumns.json": {"operation": "normalizeColumns", "cases": normalizeCases()},
		"pivotTable.json":       {"operation": "pivotTable", "cases": pivotCases()},
		"unpivotTable.json":     {"operation": "unpivotTable", "cases": unpivotCases()},
		"splitTable.json":       {"operation": "splitTable", "cases": splitCases()},
		"mergeTables.json":      {"operation": "mergeTables", "cases": mergeCases()},
	} {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		e.SetIndent("", " ")
		if err := e.Encode(f); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := root.WriteFile(path.Join("cases", name), b.Bytes(), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func made(note string, req m, resp m) m {
	c := m{"note": note, "source": "reference", "request": req}
	for k, v := range resp {
		c[k] = v
	}
	return c
}

func table(columns []string, rows ...[]string) m {
	if rows == nil {
		rows = [][]string{}
	}
	return m{"columns": columns, "rows": rows}
}

func r(cells ...string) []string { return append([]string{}, cells...) }

func cols(names ...string) []string { return names }
