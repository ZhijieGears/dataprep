// Package sqlite runs the cases on SQLite translated to Go (github.com/ncruces/go-sqlite3 v0.39.0, wasm2go, no
// cgo), in an in-memory database in process: Prepare decodes the request outside the timing; Run loads the rows
// into tables, runs one SQL query and reads the rows back into a table, as a caller holding rows would (devkit
// v0.16.2 README, bench/).
package sqlite

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/ncruces/go-sqlite3"

	"github.com/ZhijieGears/dataprep/gen"
)

type request interface{ UnmarshalJSON([]byte) error }

func prepare[R any, P interface {
	*R
	request
}](c map[string]any) any {
	b, err := json.Marshal(c["request"])
	if err != nil {
		panic(err)
	}
	p := P(new(R))
	if err := p.UnmarshalJSON(b); err != nil {
		panic(err)
	}
	conn()
	return p
}

var (
	PrepareUnpivot = prepare[gen.UnpivotRequest]
	PrepareMerge   = prepare[gen.MergeRequest]
)

var conn = sync.OnceValue(func() *sqlite3.Conn {
	c, err := sqlite3.Open(":memory:")
	if err != nil {
		panic(err)
	}
	return c
})

var mu sync.Mutex

func ident(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// load creates, in SQLite 3 (go-sqlite3 v0.39.0), table name with the table's columns and inserts its rows in one transaction; rowid keeps their
// order.
func load(c *sqlite3.Conn, name string, t gen.Table) {
	cols := make([]string, len(t.Columns))
	marks := make([]string, len(t.Columns))
	for i, col := range t.Columns {
		cols[i] = ident(col) + " TEXT"
		marks[i] = "?"
	}
	must(c.Exec(fmt.Sprintf("CREATE TABLE %s (%s)", name, strings.Join(cols, ", "))))
	st, _, err := c.Prepare(fmt.Sprintf("INSERT INTO %s VALUES (%s)", name, strings.Join(marks, ", ")))
	must(err)
	defer func() { _ = st.Close() }()
	for _, row := range t.Rows {
		for i := range t.Columns {
			v := ""
			if i < len(row) {
				v = row[i]
			}
			must(st.BindText(i+1, v))
		}
		must(st.Exec())
	}
}

// query runs q in a SQLite 3 (go-sqlite3 v0.39.0) transaction that loads the tables first and is rolled back after, so every call starts empty;
// args bind the positional parameters, nulls the named ones :null0, :null1 ...
func query(tables []gen.Table, q string, args, nulls, columns []string) *gen.TableResult {
	mu.Lock()
	defer mu.Unlock()
	c := conn()
	must(c.Exec("BEGIN"))
	defer func() { must(c.Exec("ROLLBACK")) }()
	for i, t := range tables {
		load(c, fmt.Sprintf("t%d", i), t)
	}
	st, _, err := c.Prepare(q)
	must(err)
	defer func() { _ = st.Close() }()
	for i, a := range args {
		must(st.BindText(i+1, a))
	}
	for i, n := range nulls {
		if k := st.BindIndex(fmt.Sprintf(":null%d", i)); k > 0 {
			must(st.BindText(k, n))
		}
	}
	out := &gen.TableResult{Table: gen.Table{Columns: columns, Rows: [][]string{}}, Problems: []gen.RowProblem{}}
	n := st.ColumnCount()
	for st.Step() {
		row := make([]string, n)
		for i := range row {
			row[i] = st.ColumnText(i)
		}
		out.Table.Rows = append(out.Table.Rows, row)
	}
	must(st.Err())
	return out
}

func nullsOf(n []string) []string {
	if n == nil {
		return []string{""}
	}
	return n
}

// Unpivot is unpivotTable of contract/openapi.yaml as a UNION ALL of one SELECT per unpivoted column, ordered by row, then column.
func Unpivot(in any) any {
	req, ok := in.(*gen.UnpivotRequest)
	if !ok {
		return nil
	}
	melt := req.Columns
	if melt == nil {
		for _, c := range req.Table.Columns {
			if !slices.Contains(req.ID, c) {
				melt = append(melt, c)
			}
		}
	}
	ids := make([]string, len(req.ID))
	for i, id := range req.ID {
		ids[i] = ident(id)
	}
	var selects, args []string
	for k, m := range melt {
		sel := slices.Concat([]string{"rowid AS r", fmt.Sprintf("%d AS k", k)}, ids, []string{"? AS key", ident(m) + " AS value"})
		selects = append(selects, "SELECT "+strings.Join(sel, ", ")+" FROM t0")
		args = append(args, m)
	}
	columns := slices.Concat(req.ID, []string{req.KeyName, req.ValueName})
	if len(selects) == 0 {
		return &gen.TableResult{Table: gen.Table{Columns: columns, Rows: [][]string{}}, Problems: []gen.RowProblem{}}
	}
	where := ""
	if req.DropNulls.Or(false) {
		nulls := nullsOf(req.Nulls)
		where = " WHERE value NOT IN (" + strings.Repeat("?, ", len(nulls)-1) + "?)"
		args = append(args, nulls...)
	}
	outCols := slices.Concat(ids, []string{"key", "value"})
	q := "SELECT " + strings.Join(outCols, ", ") + " FROM (" + strings.Join(selects, " UNION ALL ") + ")" + where + " ORDER BY r, k"
	return query([]gen.Table{req.Table}, q, args, nil, columns)
}

// Append is mergeTables of contract/openapi.yaml in append mode: a UNION ALL of the tables with ” for the columns a table lacks.
func Append(in any) any {
	req, ok := in.(*gen.MergeRequest)
	if !ok {
		return nil
	}
	var columns []string
	for _, t := range req.Tables {
		for _, c := range t.Columns {
			if !slices.Contains(columns, c) {
				columns = append(columns, c)
			}
		}
	}
	if req.Columns.Or(gen.MergeRequestColumnsUnion) == gen.MergeRequestColumnsSame {
		for _, t := range req.Tables {
			if len(t.Columns) != len(columns) {
				return "column conflict"
			}
		}
	}
	var selects []string
	for i, t := range req.Tables {
		sel := []string{fmt.Sprintf("%d AS t", i), "rowid AS r"}
		for _, c := range columns {
			if slices.Contains(t.Columns, c) {
				sel = append(sel, ident(c))
			} else {
				sel = append(sel, "''")
			}
		}
		selects = append(selects, fmt.Sprintf("SELECT %s FROM t%d", strings.Join(sel, ", "), i))
	}
	q := "SELECT * FROM (" + strings.Join(selects, " UNION ALL ") + ") ORDER BY t, r"
	r := query(req.Tables, q, nil, nil, columns)
	for i, row := range r.Table.Rows {
		r.Table.Rows[i] = row[2:]
	}
	return r
}

// Join is mergeTables in join mode: the tables joined left to right with INNER, LEFT or FULL JOIN on the keys,
// ordered as contract/openapi.yaml says: each step's left rows in order with their matches in the right table's
// order, then (full) the right rows without a match.
func Join(in any) any {
	req, ok := in.(*gen.MergeRequest)
	if !ok {
		return nil
	}
	kind := map[gen.MergeRequestHow]string{gen.MergeRequestHowInner: "JOIN", gen.MergeRequestHowLeft: "LEFT JOIN", gen.MergeRequestHowFull: "FULL JOIN"}[req.How.Or(gen.MergeRequestHowInner)]
	key := func(k string, upto int) string {
		var parts []string
		for i := 0; i <= upto; i++ {
			parts = append(parts, fmt.Sprintf("t%d.%s", i, ident(k)))
		}
		if len(parts) == 1 {
			return parts[0]
		}
		return "coalesce(" + strings.Join(parts, ", ") + ")"
	}
	columns := slices.Clone(req.Keys)
	var sel []string
	for _, k := range req.Keys {
		sel = append(sel, "coalesce("+key(k, len(req.Tables)-1)+", '')")
	}
	for i, t := range req.Tables {
		for _, c := range t.Columns {
			if !slices.Contains(req.Keys, c) {
				columns = append(columns, c)
				sel = append(sel, fmt.Sprintf("coalesce(t%d.%s, '')", i, ident(c)))
			}
		}
	}
	from := "t0"
	order := []string{"t0.rowid"}
	for i := 1; i < len(req.Tables); i++ {
		var on []string
		for _, k := range req.Keys {
			on = append(on, fmt.Sprintf("%s = t%d.%s", key(k, i-1), i, ident(k)))
		}
		from += fmt.Sprintf(" %s t%d ON %s", kind, i, strings.Join(on, " AND "))
		var none []string
		for j := range i {
			none = append(none, fmt.Sprintf("t%d.rowid IS NULL", j))
		}
		order = slices.Concat([]string{"(" + strings.Join(none, " AND ") + ")"}, order, []string{fmt.Sprintf("t%d.rowid", i)})
	}
	q := fmt.Sprintf("SELECT %s FROM %s ORDER BY %s", strings.Join(sel, ", "), from, strings.Join(order, ", "))
	return query(req.Tables, q, nil, nil, columns)
}

var (
	PrepareMap   = prepare[gen.MapRequest]
	PrepareSplit = prepare[gen.SplitRequest]
)

// isNull is the SQLite 3 (go-sqlite3 v0.39.0) expression that tells whether expr is one of the request's nulls, bound as :null0, :null1 ...
func isNull(expr string, nulls []string) string {
	marks := make([]string, len(nulls))
	for i := range nulls {
		marks[i] = fmt.Sprintf(":null%d", i)
	}
	return expr + " IN (" + strings.Join(marks, ", ") + ")"
}

// Map is mapTable as one SELECT: CASE for nulls and defaults, a join of the non-null cells (concat_ws skips
// NULL), the codes as a lookup table (the first row of a from wins), and a second query for the unmapped cells
// to report.
func Map(in any) any {
	req, ok := in.(*gen.MapRequest)
	if !ok {
		return nil
	}
	nulls := nullsOf(req.Nulls)
	var tables []gen.Table
	tables = append(tables, req.Table)
	var sel, names []string
	var problems []string
	for i, c := range req.Columns {
		names = append(names, c.Name)
		var src string
		switch {
		case c.Value.Set:
			src = "'" + strings.ReplaceAll(c.Value.Value, "'", "''") + "'"
		case c.Join.Set:
			var parts []string
			for _, j := range c.Join.Value.Columns {
				parts = append(parts, fmt.Sprintf("CASE WHEN %s THEN NULL ELSE %s END", isNull(ident(j), nulls), ident(j)))
			}
			sep := strings.ReplaceAll(c.Join.Value.Separator.Or(" "), "'", "''")
			src = fmt.Sprintf("coalesce(concat_ws('%s', %s), '')", sep, strings.Join(parts, ", "))
		default:
			src = ident(c.From.Value)
		}
		out := src
		if len(c.Codes) > 0 {
			codes := gen.Table{Columns: []string{"f", "t"}}
			for _, k := range c.Codes {
				codes.Rows = append(codes.Rows, []string{k.From, k.To})
			}
			tables = append(tables, codes)
			lookup := fmt.Sprintf("(SELECT t FROM t%d WHERE f = %s ORDER BY rowid LIMIT 1)", len(tables)-1, src)
			has := fmt.Sprintf("EXISTS (SELECT 1 FROM t%d WHERE f = %s)", len(tables)-1, src)
			miss := src
			if c.Unmapped.Or(gen.OutputColumnUnmappedKeep) == gen.OutputColumnUnmappedEmpty {
				miss = "''"
			}
			out = fmt.Sprintf("CASE WHEN %s THEN %s ELSE %s END", has, lookup, miss)
			if c.Unmapped.Or(gen.OutputColumnUnmappedKeep) == gen.OutputColumnUnmappedProblem {
				problems = append(problems, fmt.Sprintf("SELECT rowid - 1, %d, %s FROM t0 WHERE NOT (%s) AND NOT %s", i, src, isNull(src, nulls), has))
			}
		}
		def := src
		if c.Default.Set {
			def = "'" + strings.ReplaceAll(c.Default.Value, "'", "''") + "'"
		}
		sel = append(sel, fmt.Sprintf("CASE WHEN %s THEN %s ELSE %s END", isNull(src, nulls), def, out))
	}
	q := "SELECT " + strings.Join(sel, ", ") + " FROM t0 ORDER BY rowid"
	r := query(tables, q, nil, nulls, names)
	if len(problems) > 0 {
		p := query(tables, "SELECT * FROM ("+strings.Join(problems, " UNION ALL ")+") ORDER BY 1, 2", nil, nulls, nil)
		for _, row := range p.Table.Rows {
			var at, col int
			_, _ = fmt.Sscan(row[0], &at)
			_, _ = fmt.Sscan(row[1], &col)
			r.Problems = append(r.Problems, gen.RowProblem{Row: at, Column: gen.NewOptString(names[col]), Code: "unmapped", Value: gen.NewOptString(row[2])})
		}
	}
	return r
}

// Split is splitTable of contract/openapi.yaml: the rows in order cut every rows_per_part; for by, the rows ordered by the first
// appearance of their key (min(rowid) over the key's partition), cut where the key changes.
func Split(in any) any {
	req, ok := in.(*gen.SplitRequest)
	if !ok {
		return nil
	}
	t := req.Table
	cols := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = ident(c)
	}
	out := &gen.Split{Parts: []gen.Part{}}
	if n, ok := req.RowsPerPart.Get(); ok {
		all := query([]gen.Table{t}, "SELECT "+strings.Join(cols, ", ")+" FROM t0 ORDER BY rowid", nil, nil, t.Columns)
		for start := 0; start < len(all.Table.Rows); start += n {
			out.Parts = append(out.Parts, gen.Part{Table: gen.Table{Columns: t.Columns, Rows: all.Table.Rows[start:min(start+n, len(all.Table.Rows))]}})
		}
		return out
	}
	by := make([]string, len(req.By))
	for i, b := range req.By {
		by[i] = ident(b)
	}
	q := fmt.Sprintf("SELECT min(rowid) OVER (PARTITION BY %s) AS g, rowid, %s FROM t0 ORDER BY g, rowid", strings.Join(by, ", "), strings.Join(cols, ", "))
	all := query([]gen.Table{t}, q, nil, nil, nil)
	last := ""
	for _, row := range all.Table.Rows {
		if row[0] != last || len(out.Parts) == 0 {
			last = row[0]
			var key []string
			for _, b := range req.By {
				key = append(key, row[2+slices.Index(t.Columns, b)])
			}
			out.Parts = append(out.Parts, gen.Part{Key: key, Table: gen.Table{Columns: t.Columns, Rows: [][]string{}}})
		}
		p := &out.Parts[len(out.Parts)-1]
		p.Table.Rows = append(p.Table.Rows, row[2:])
	}
	return out
}
