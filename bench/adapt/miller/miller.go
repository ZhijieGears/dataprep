// Package miller runs the verbs of Miller 6.23.0 (https://github.com/johnkerl/miller, its pkg/transformers) in
// process on the cases: Prepare decodes the request outside the timing; Run turns the rows into Miller's records,
// runs the verbs and reads the records back into a table, as a caller holding rows would (devkit v0.16.2 README,
// bench/).
package miller

import (
	"encoding/json"
	"slices"

	"github.com/johnkerl/miller/v6/pkg/mlrval"
	"github.com/johnkerl/miller/v6/pkg/transformers"
	"github.com/johnkerl/miller/v6/pkg/types"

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
	PrepareUnpivot = prepare[gen.UnpivotRequest]
	PrepareMerge   = prepare[gen.MergeRequest]
)

func records(t gen.Table) []*mlrval.Mlrmap {
	out := make([]*mlrval.Mlrmap, len(t.Rows))
	for r, row := range t.Rows {
		m := mlrval.NewMlrmapAsRecord()
		for i, c := range t.Columns {
			v := ""
			if i < len(row) {
				v = row[i]
			}
			m.PutReference(c, mlrval.FromString(v))
		}
		out[r] = m
	}
	return out
}

// run sends the records through the verbs in order, then the end of the stream, as Miller 6.23.0's
// ChainTransformer does.
func run(in []*mlrval.Mlrmap, verbs ...transformers.RecordTransformer) []*mlrval.Mlrmap {
	ctx := types.NewNilContext()
	stream := make([]*types.RecordAndContext, 0, len(in)+1)
	for _, m := range in {
		stream = append(stream, types.NewRecordAndContext(m, ctx))
	}
	stream = append(stream, types.NewEndOfStreamMarker(ctx))
	inDone, outDone := make(chan bool, 1), make(chan bool, 1)
	for _, v := range verbs {
		var next []*types.RecordAndContext
		for _, rc := range stream {
			if err := v.Transform(rc, &next, inDone, outDone); err != nil {
				panic(err)
			}
		}
		stream = next
	}
	out := make([]*mlrval.Mlrmap, 0, len(stream))
	for _, rc := range stream {
		if !rc.EndOfStream {
			out = append(out, rc.Record)
		}
	}
	return out
}

func tableOf(columns []string, recs []*mlrval.Mlrmap) gen.TableResult {
	if len(recs) > 0 && columns == nil {
		for e := recs[0].Head; e != nil; e = e.Next {
			columns = append(columns, e.Key)
		}
	}
	rows := make([][]string, len(recs))
	for r, m := range recs {
		row := make([]string, 0, len(columns))
		for e := m.Head; e != nil; e = e.Next {
			row = append(row, e.Value.String())
		}
		rows[r] = row
	}
	return gen.TableResult{Table: gen.Table{Columns: columns, Rows: rows}, Problems: []gen.RowProblem{}}
}

func isNull(v string, nulls []string) bool {
	if nulls == nil {
		return v == ""
	}
	return slices.Contains(nulls, v)
}

// Unpivot is unpivotTable with Miller 6.23.0's cut -o -f and reshape (wide to long); Miller has no option to
// leave out empty cells, so drop_nulls filters its output.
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
	cut, err := transformers.NewTransformerCut(slices.Concat(req.ID, melt), true, false, false)
	if err != nil {
		panic(err)
	}
	reshape, err := transformers.NewTransformerReshape(melt, nil, req.KeyName, req.ValueName, "", "", false, false)
	if err != nil {
		panic(err)
	}
	out := run(records(req.Table), cut, reshape)
	if req.DropNulls.Or(false) {
		kept := out[:0]
		for _, m := range out {
			if !isNull(m.Get(req.ValueName).String(), req.Nulls) {
				kept = append(kept, m)
			}
		}
		out = kept
	}
	r := tableOf(slices.Concat(req.ID, []string{req.KeyName, req.ValueName}), out)
	return &r
}

// Append is mergeTables in append mode with Miller 6.23.0's unsparsify: the union of the columns in the order first seen,
// missing cells empty. For columns same the adapter checks the sets first.
func Append(in any) any {
	req, ok := in.(*gen.MergeRequest)
	if !ok {
		return nil
	}
	if req.Columns.Or(gen.MergeRequestColumnsUnion) == gen.MergeRequestColumnsSame {
		first := slices.Sorted(slices.Values(req.Tables[0].Columns))
		for _, t := range req.Tables[1:] {
			if !slices.Equal(first, slices.Sorted(slices.Values(t.Columns))) {
				return "column conflict"
			}
		}
	}
	var all []*mlrval.Mlrmap
	var columns []string
	for _, t := range req.Tables {
		all = append(all, records(t)...)
		for _, c := range t.Columns {
			if !slices.Contains(columns, c) {
				columns = append(columns, c)
			}
		}
	}
	u, err := transformers.NewTransformerUnsparsify("", nil)
	if err != nil {
		panic(err)
	}
	r := tableOf(columns, run(all, u))
	return &r
}
