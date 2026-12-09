// Package golars runs the cases on golars v0.1.8 (https://github.com/Gaurav-Gosain/golars), a pure-Go DataFrame
// library on Apache Arrow modelled on Polars: Prepare decodes the request outside the timing; Run builds the
// frames from the rows (one Arrow string array per column), runs the library's operation and reads the cells back
// into a table, as a caller holding rows would (devkit v0.16.2 README, bench/).
package golars

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/Gaurav-Gosain/golars/dataframe"
	"github.com/Gaurav-Gosain/golars/series"
	"github.com/apache/arrow-go/v18/arrow/array"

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
	return p
}

var (
	PrepareMerge = prepare[gen.MergeRequest]
	PrepareSplit = prepare[gen.SplitRequest]
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// frame builds a golars v0.1.8 frame with the given columns in order; a column the table lacks is all empty.
func frame(t gen.Table, columns []string) *dataframe.DataFrame {
	cols := make([]*series.Series, len(columns))
	for k, name := range columns {
		i := slices.Index(t.Columns, name)
		values := make([]string, len(t.Rows))
		if i >= 0 {
			for r, row := range t.Rows {
				if i < len(row) {
					values[r] = row[i]
				}
			}
		}
		s, err := series.FromString(name, values, nil)
		must(err)
		cols[k] = s
	}
	df, err := dataframe.New(cols...)
	must(err)
	return df
}

func rows(df *dataframe.DataFrame) [][]string {
	out := make([][]string, df.Height())
	for r := range out {
		out[r] = make([]string, df.Width())
	}
	for c, s := range df.Columns() {
		r := 0
		for _, chunk := range s.Chunks() {
			a, ok := chunk.(*array.String)
			if !ok {
				panic("golars: not a string column")
			}
			for i := range a.Len() {
				out[r][c] = a.Value(i)
				r++
			}
		}
	}
	return out
}

// Append is mergeTables of contract/openapi.yaml in append mode: each table as a frame of the united columns, then Concat, which wants
// the same columns in the same order.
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
	frames := make([]*dataframe.DataFrame, len(req.Tables))
	for i, t := range req.Tables {
		if req.Columns.Or(gen.MergeRequestColumnsUnion) == gen.MergeRequestColumnsSame && len(t.Columns) != len(columns) {
			return "column conflict"
		}
		frames[i] = frame(t, columns)
	}
	df, err := dataframe.Concat(frames...)
	must(err)
	out := &gen.TableResult{Table: gen.Table{Columns: columns, Rows: rows(df)}, Problems: []gen.RowProblem{}}
	df.Release()
	for _, f := range frames {
		f.Release()
	}
	return out
}

// Split is splitTable of contract/openapi.yaml with Slice for rows_per_part and PartitionBy for the keys (first appearance, rows in order).
func Split(in any) any {
	req, ok := in.(*gen.SplitRequest)
	if !ok {
		return nil
	}
	t := req.Table
	df := frame(t, t.Columns)
	defer df.Release()
	out := &gen.Split{Parts: []gen.Part{}}
	if n, ok := req.RowsPerPart.Get(); ok {
		for start := 0; start < df.Height(); start += n {
			end := min(start+n, df.Height())
			p, err := df.Slice(start, end-start)
			must(err)
			out.Parts = append(out.Parts, gen.Part{Table: gen.Table{Columns: t.Columns, Rows: rows(p)}})
			p.Release()
		}
		return out
	}
	parts, err := df.PartitionBy(context.Background(), req.By...)
	must(err)
	for _, p := range parts {
		rs := rows(p)
		key := make([]string, len(req.By))
		for i, b := range req.By {
			key[i] = rs[0][slices.Index(t.Columns, b)]
		}
		out.Parts = append(out.Parts, gen.Part{Key: key, Table: gen.Table{Columns: t.Columns, Rows: rs}})
		p.Release()
	}
	return out
}
