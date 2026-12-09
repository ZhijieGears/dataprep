package dataprep

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ZhijieGears/dataprep/gen"
	"github.com/ZhijieGears/dataprep/internal/casejson"
	"github.com/ZhijieGears/dataprep/ops"
)

// duckdbTypes maps the types DuckDB 2.0.1's sniff_csv gives to contract/openapi.yaml's ColumnType.
var duckdbTypes = map[string]string{
	"BIGINT": "integer", "INTEGER": "integer", "DOUBLE": "number", "DATE": "date", "BOOLEAN": "boolean",
	"TIMESTAMP": "datetime", "TIMESTAMP WITH TIME ZONE": "datetime", "TIME": "time", "VARCHAR": "string",
}

// layoutDiffers lists the cases of tests/cases/detectLayout.json on which detectLayout and DuckDB's sniffer
// (tests/sources/duckdb-sniff-layout.json) disagree, with why; on every other case they agree on whether there is
// a header, the row it is on (or where headerless data starts) and the type of every column.
var layoutDiffers = map[string]string{
	"clean table: header on the first row, typed columns":                                 "DuckDB's TIME does not read a time with an offset (18:00:00Z); Table Schema's time does",
	"title, blank row, header, data, blank row and a note":                                "DuckDB takes the title line's width for the whole file and reads one column",
	"header of two rows: group labels carried over their columns":                         "DuckDB reads one header row: the group labels become the header and the column names below become data",
	"header of two rows joined by a given separator":                                      "DuckDB skips to the group labels' row and takes it as the only header row",
	"blank rows inside the data; threshold below 1 keeps a stray text in a number column": "DuckDB has no threshold: one stray text makes the column VARCHAR",
	"empty and repeated names; ragged rows and trailing blank cells":                      "DuckDB reads the ragged rows as one column",
	"scan_rows limits the header search to the first rows":                                "the request limits the search to the title rows; DuckDB samples the whole file and skips them",
	"an empty grid":   "DuckDB still gives one VARCHAR column for an empty file",
	"only blank rows": "DuckDB gives the blank rows' columns as VARCHAR; the contract has no columns without data",
}

func TestLayoutAgainstDuckDB(t *testing.T) {
	var ref struct {
		Reference map[string]any `json:"reference"`
		Entries   []struct {
			Note      string   `json:"note"`
			HasHeader bool     `json:"has_header"`
			SkipRows  int      `json:"skip_rows"`
			Types     []string `json:"types"`
		} `json:"entries"`
	}
	b, err := os.ReadFile(filepath.Join("tests", "sources", "duckdb-sniff-layout.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := casejson.Decode(b, &ref); err != nil {
		t.Fatal(err)
	}
	f := readCases(t, filepath.Join("tests", "cases", "detectLayout.json"))
	if len(f.Cases) != len(ref.Entries) {
		t.Fatalf("%d cases, %d DuckDB entries: rerun tests/sources/duckdb-sniff-layout.sh", len(f.Cases), len(ref.Entries))
	}
	differs := map[string]bool{}
	for i, c := range f.Cases {
		e := ref.Entries[i]
		if c["note"] != e.Note {
			t.Fatalf("case %d is %q, DuckDB entry %q: rerun tests/sources/duckdb-sniff-layout.sh", i, c["note"], e.Note)
		}
		var req gen.LayoutRequest
		body, _ := json.Marshal(c["request"])
		if err := req.UnmarshalJSON(body); err != nil {
			t.Fatal(err)
		}
		got := ops.DetectLayout(&req)
		at := got.DataStart
		if n := len(got.HeaderRows); n > 0 {
			at = got.HeaderRows[n-1]
		}
		var types []string
		for _, col := range got.Columns {
			types = append(types, string(col.Type))
		}
		var theirs []string
		for _, ty := range e.Types {
			theirs = append(theirs, duckdbTypes[ty])
		}
		if (len(got.HeaderRows) > 0) != e.HasHeader || at != e.SkipRows || !slices.Equal(types, theirs) {
			differs[e.Note] = true
		}
	}
	for note := range differs {
		if _, ok := layoutDiffers[note]; !ok {
			t.Errorf("%q: detectLayout and DuckDB disagree, and layoutDiffers does not say why", note)
		}
	}
	for _, note := range slices.Sorted(maps.Keys(layoutDiffers)) {
		if !differs[note] {
			t.Errorf("%q: layoutDiffers lists it, but detectLayout and DuckDB agree", note)
		}
	}
	if name, _ := ref.Reference["name"].(string); !strings.Contains(name, "DuckDB") {
		t.Errorf("reference %v", ref.Reference)
	}
}

// frictionlessCodes maps frictionless-py 5.21.0's error types, and the constraint its constraint-error names, to
// contract/openapi.yaml's ProblemCode.
var frictionlessCodes = map[string]string{
	"type-error": "type", "unique-error": "unique", "primary-key": "unique_key", "foreign-key": "reference",
	"missing-cell": "missing_cells", "extra-cell": "extra_cells",
	`constraint "required"`: "required", `constraint "minimum"`: "minimum", `constraint "maximum"`: "maximum",
	`constraint "minLength"`: "min_length", `constraint "maxLength"`: "max_length", `constraint "pattern"`: "pattern",
	`constraint "enum"`: "enum",
}

// The cases frictionless-py 5.21.0 can express (tests/sources/frictionless-validate.json) give the same problems, by row,
// column and code, as validateRows; frictionless names the latest earlier row of a unique value, the contract the
// first, so first_row is not compared.
func TestValidateAgainstFrictionless(t *testing.T) {
	var ref struct {
		Entries []struct {
			Note   string `json:"note"`
			Errors []struct {
				Type  string `json:"type"`
				Row   int    `json:"row"`
				Field string `json:"field"`
				Note  string `json:"note"`
			} `json:"errors"`
		} `json:"entries"`
	}
	b, err := os.ReadFile(filepath.Join("tests", "sources", "frictionless-validate.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := casejson.Decode(b, &ref); err != nil {
		t.Fatal(err)
	}
	f := readCases(t, filepath.Join("tests", "cases", "validateRows.json"))
	byNote := map[any]map[string]any{}
	for _, c := range f.Cases {
		byNote[c["note"]] = c
	}
	if len(ref.Entries) < 6 {
		t.Fatalf("%d frictionless entries: rerun tests/sources/frictionless-validate.sh", len(ref.Entries))
	}
	for _, e := range ref.Entries {
		c, ok := byNote[e.Note]
		if !ok {
			t.Fatalf("no case %q: rerun tests/sources/frictionless-validate.sh", e.Note)
		}
		var want []string
		for _, x := range e.Errors {
			code := frictionlessCodes[x.Type]
			if x.Type == "constraint-error" {
				code = frictionlessCodes[strings.SplitN(x.Note, " is ", 2)[0]]
			}
			if code == "" {
				t.Fatalf("%q: frictionless error %s %q has no code", e.Note, x.Type, x.Note)
			}
			column := x.Field
			if code == "unique_key" || code == "reference" || code == "missing_cells" || code == "extra_cells" {
				column = ""
			}
			want = append(want, fmt.Sprintf("%d %s %s", x.Row-2, column, code))
		}
		var req gen.ValidateRequest
		body, _ := json.Marshal(c["request"])
		if err := req.UnmarshalJSON(body); err != nil {
			t.Fatal(err)
		}
		req.MaxProblems = gen.NewOptInt(1000000)
		got, err := ops.ValidateRows(&req)
		if err != nil {
			t.Fatal(err)
		}
		var have []string
		for _, p := range got.Problems {
			have = append(have, fmt.Sprintf("%d %s %s", p.Row, p.Column.Or(""), p.Code))
		}
		slices.Sort(want)
		slices.Sort(have)
		if !slices.Equal(have, want) {
			t.Errorf("%q:\n validateRows %v\n frictionless %v", e.Note, have, want)
		}
	}
}

type pandasRef struct {
	Profile []struct {
		Note    string           `json:"note"`
		Columns []map[string]any `json:"columns"`
	} `json:"profileColumns"`
	Map       []pandasRows `json:"mapTable"`
	Normalize []pandasRows `json:"normalizeColumns"`
	Pivot     []struct {
		Note  string     `json:"note"`
		Cells [][]string `json:"cells"`
	} `json:"pivotTable"`
	Split []struct {
		Note  string `json:"note"`
		Parts []struct {
			Key  []string   `json:"key"`
			Rows [][]string `json:"rows"`
		} `json:"parts"`
	} `json:"splitTable"`
	Merge []pandasRows `json:"mergeTables"`
}

type pandasRows struct {
	Note    string     `json:"note"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

func request[R any, P interface {
	*R
	UnmarshalJSON([]byte) error
}](t *testing.T, file string, note string) P {
	t.Helper()
	for _, c := range readCases(t, filepath.Join("tests", "cases", file)).Cases {
		if c["note"] == note {
			body, _ := json.Marshal(c["request"])
			p := P(new(R))
			if err := p.UnmarshalJSON(body); err != nil {
				t.Fatal(err)
			}
			return p
		}
	}
	t.Fatalf("%s has no case %q: rerun tests/sources/pandas-reference.sh", file, note)
	return nil
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

func float(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func rowKeys(rows [][]string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = strings.Join(r, "\x1f")
	}
	slices.Sort(out)
	return out
}

// pandasOnly are the pivot cells pandas 3.1.2 gives and pivotTable does not: pandas' sum of no numbers is 0
// (min_count=0), contract/openapi.yaml leaves such a cell to fill.
var pandasOnly = map[string][]string{
	"aggregate sum; two index columns; missing combinations get fill": {"S\x1f2025\x1fMar\x1f0"},
}

// pandas 3.1.2 (tests/sources/pandas-reference.json) on the cases it can express gives what the operations give:
// the counts and statistics of profileColumns (quartiles by pandas' default linear interpolation), the rows of
// mapTable and normalizeColumns, the non-empty cells of pivotTable, the parts of splitTable and the rows, in any
// order, of mergeTables' joins (pandas sorts an outer join).
func TestAgainstPandas(t *testing.T) {
	var ref pandasRef
	b, err := os.ReadFile(filepath.Join("tests", "sources", "pandas-reference.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &ref); err != nil {
		t.Fatal(err)
	}
	if len(ref.Profile) == 0 || len(ref.Map) == 0 || len(ref.Normalize) == 0 || len(ref.Pivot) == 0 || len(ref.Split) == 0 || len(ref.Merge) == 0 {
		t.Fatal("an operation has no pandas entries: rerun tests/sources/pandas-reference.sh")
	}
	for _, e := range ref.Profile {
		got, err := ops.ProfileColumns(request[gen.ProfileRequest](t, "profileColumns.json", e.Note))
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range e.Columns {
			c := got.Columns[i]
			if float64(c.Count) != want["count"] || float64(c.Nulls) != want["nulls"] || float64(c.Distinct) != want["distinct"] {
				t.Errorf("%q column %s: counts %d %d %d, pandas %v", e.Note, c.Name, c.Count, c.Nulls, c.Distinct, want)
			}
			n, ok := c.Numbers.Get()
			if _, has := want["mean"]; has != ok {
				t.Errorf("%q column %s: numbers %v, pandas %v", e.Note, c.Name, ok, want)
				continue
			}
			if !ok {
				continue
			}
			for k, v := range map[string]float64{"mean": n.Mean.Value, "q1": float(n.Q1), "median": float(n.Median), "q3": float(n.Q3), "min": float(n.Min), "max": float(n.Max)} {
				if w, _ := want[k].(float64); !near(v, w) {
					t.Errorf("%q column %s: %s %v, pandas %v", e.Note, c.Name, k, v, w)
				}
			}
			if w, has := want["stddev"].(float64); has != n.Stddev.Set || (has && !near(n.Stddev.Value, w)) {
				t.Errorf("%q column %s: stddev %v, pandas %v", e.Note, c.Name, n.Stddev, want["stddev"])
			}
		}
	}
	for _, e := range ref.Map {
		got, err := ops.MapTable(request[gen.MapRequest](t, "mapTable.json", e.Note))
		if err != nil || !slices.EqualFunc(got.Table.Rows, e.Rows, slices.Equal) {
			t.Errorf("%q: mapTable %v %v, pandas %v", e.Note, got.Table.Rows, err, e.Rows)
		}
	}
	for _, e := range ref.Normalize {
		got, err := ops.NormalizeColumns(t.Context(), request[gen.NormalizeRequest](t, "normalizeColumns.json", e.Note), nil)
		if err != nil || !slices.EqualFunc(got.Table.Rows, e.Rows, slices.Equal) {
			t.Errorf("%q: normalizeColumns %v %v, pandas %v", e.Note, got.Table.Rows, err, e.Rows)
		}
	}
	for _, e := range ref.Pivot {
		req := request[gen.PivotRequest](t, "pivotTable.json", e.Note)
		got, err := ops.PivotTable(req)
		if err != nil {
			t.Fatal(err)
		}
		var cells []string
		for _, row := range got.Table.Rows {
			for k := len(req.Index); k < len(row); k++ {
				if row[k] != req.Fill.Or("") {
					cells = append(cells, strings.Join(slices.Concat(row[:len(req.Index)], []string{got.Table.Columns[k], strconv.FormatFloat(float(row[k]), 'g', 12, 64)}), "\x1f"))
				}
			}
		}
		var want []string
		for _, c := range e.Cells {
			want = append(want, strings.Join(slices.Concat(c[:len(c)-1], []string{strconv.FormatFloat(float(c[len(c)-1]), 'g', 12, 64)}), "\x1f"))
		}
		want = slices.DeleteFunc(want, func(c string) bool { return slices.Contains(pandasOnly[e.Note], c) })
		slices.Sort(cells)
		slices.Sort(want)
		if !slices.Equal(cells, want) {
			t.Errorf("%q: pivotTable %q, pandas %q", e.Note, cells, want)
		}
	}
	for _, e := range ref.Split {
		got, err := ops.SplitTable(request[gen.SplitRequest](t, "splitTable.json", e.Note))
		if err != nil || len(got.Parts) != len(e.Parts) {
			t.Fatalf("%q: %d parts %v, pandas %d", e.Note, len(got.Parts), err, len(e.Parts))
		}
		for i, p := range got.Parts {
			w := e.Parts[i]
			rows := make([][]string, len(p.Table.Rows))
			for r, row := range p.Table.Rows {
				rows[r] = append(slices.Clone(row), make([]string, len(p.Table.Columns)-len(row))...)
			}
			if !slices.Equal(p.Key, w.Key) || !slices.EqualFunc(rows, w.Rows, slices.Equal) {
				t.Errorf("%q part %d: %v %v, pandas %v %v", e.Note, i, p.Key, rows, w.Key, w.Rows)
			}
		}
	}
	for _, e := range ref.Merge {
		got, err := ops.MergeTables(request[gen.MergeRequest](t, "mergeTables.json", e.Note))
		if err != nil || !slices.Equal(got.Table.Columns, e.Columns) || !slices.Equal(rowKeys(got.Table.Rows), rowKeys(e.Rows)) {
			t.Errorf("%q: mergeTables %v %v %v, pandas %v %v", e.Note, got.Table.Columns, got.Table.Rows, err, e.Columns, e.Rows)
		}
	}
}
