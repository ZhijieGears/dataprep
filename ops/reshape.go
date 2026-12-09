package ops

import (
	"slices"
	"strconv"

	"github.com/ZhijieGears/dataprep/gen"
)

type pivotCell struct {
	set      bool
	text     string
	firstRow int
	count    int
	sum      summer
	best     dec
	numbers  int
}

// PivotTable is pivotTable of contract/openapi.yaml.
func PivotTable(req *gen.PivotRequest) (*gen.TableResult, error) {
	t, err := newTable(req.Table, false)
	if err != nil {
		return nil, err
	}
	nulls := newNulls(req.Nulls)
	idx, err := t.cols(req.Index)
	if err != nil {
		return nil, err
	}
	kc, err := t.col(req.Key)
	if err != nil {
		return nil, err
	}
	vc, err := t.col(req.Value)
	if err != nil {
		return nil, err
	}
	if slices.Contains(idx, kc) || slices.Contains(idx, vc) || kc == vc {
		return nil, requestErr(CodeInvalidRule, "the key and value columns must differ from each other and from the index")
	}
	agg := req.Aggregate.Or(gen.PivotRequestAggregateNone)
	indexNames := map[string]bool{}
	for _, n := range req.Index {
		indexNames[n] = true
	}
	groups := map[string]int{}
	var groupRows []int
	var cells [][]pivotCell
	keys := map[string]int{}
	var keyNames []string
	problems := []gen.RowProblem{}
	var buf []byte
	for r, row := range t.rows {
		k := cell(row, kc)
		if nulls.is(k) {
			problems = append(problems, gen.RowProblem{Row: r, Column: gen.NewOptString(req.Key), Code: ProblemEmptyKey, Value: gen.NewOptString(k)})
			continue
		}
		ki, ok := keys[k]
		if !ok {
			if indexNames[k] {
				return nil, requestErr(CodeColumnConflict, "the key %q is the name of an index column", k)
			}
			ki = len(keyNames)
			keys[k] = ki
			keyNames = append(keyNames, k)
		}
		buf = keyOf(row, idx, buf)
		g, ok := groups[string(buf)]
		if !ok {
			g = len(groupRows)
			groups[string(buf)] = g
			groupRows = append(groupRows, r)
			cells = append(cells, nil)
		}
		if ki >= len(cells[g]) {
			cells[g] = append(cells[g], make([]pivotCell, ki+1-len(cells[g]))...)
		}
		pc := &cells[g][ki]
		v := cell(row, vc)
		valueAt := func(code gen.ProblemCode) gen.RowProblem {
			return gen.RowProblem{Row: r, Column: gen.NewOptString(req.Value), Code: code, Value: gen.NewOptString(v)}
		}
		switch agg {
		case gen.PivotRequestAggregateNone:
			if pc.set {
				p := valueAt(ProblemDuplicate)
				p.FirstRow = gen.NewOptInt(pc.firstRow)
				problems = append(problems, p)
				continue
			}
			pc.text, pc.firstRow = v, r
		case gen.PivotRequestAggregateFirst:
			if !pc.set {
				pc.text = v
			}
		case gen.PivotRequestAggregateLast:
			pc.text = v
		case gen.PivotRequestAggregateCount:
			if !nulls.is(v) {
				pc.count++
			}
		case gen.PivotRequestAggregateSum, gen.PivotRequestAggregateMin, gen.PivotRequestAggregateMax:
			if nulls.is(v) {
				break
			}
			if classify(v)&kNumber == 0 {
				problems = append(problems, valueAt(ProblemNotANumber))
				break
			}
			d := parseDec(v)
			switch {
			case agg == gen.PivotRequestAggregateSum:
				pc.sum.add(d)
			case pc.numbers == 0,
				agg == gen.PivotRequestAggregateMin && cmpDec(d, pc.best) < 0,
				agg == gen.PivotRequestAggregateMax && cmpDec(d, pc.best) > 0:
				pc.best, pc.text = d, v
			}
			pc.numbers++
		}
		pc.set = true
	}
	fill := req.Fill.Or("")
	columns := slices.Concat(req.Index, keyNames)
	out := make([][]string, len(groupRows))
	for g, first := range groupRows {
		o := make([]string, len(columns))
		for i, c := range idx {
			o[i] = cell(t.rows[first], c)
		}
		for k := range keyNames {
			v := fill
			if k < len(cells[g]) && cells[g][k].set {
				pc := &cells[g][k]
				switch agg {
				case gen.PivotRequestAggregateCount:
					v = strconv.Itoa(pc.count)
				case gen.PivotRequestAggregateSum:
					if pc.sum.total != nil {
						v = pc.sum.result().String()
					}
				case gen.PivotRequestAggregateMin, gen.PivotRequestAggregateMax:
					if pc.numbers > 0 {
						v = pc.text
					}
				case gen.PivotRequestAggregateNone, gen.PivotRequestAggregateFirst, gen.PivotRequestAggregateLast:
					v = pc.text
				}
			}
			o[len(idx)+k] = v
		}
		out[g] = o
	}
	return &gen.TableResult{Table: gen.Table{Columns: columns, Rows: out}, Problems: problems}, nil
}

// UnpivotTable is unpivotTable of contract/openapi.yaml.
func UnpivotTable(req *gen.UnpivotRequest) (*gen.TableResult, error) {
	t, err := newTable(req.Table, false)
	if err != nil {
		return nil, err
	}
	nulls := newNulls(req.Nulls)
	ids, err := t.cols(req.ID)
	if err != nil {
		return nil, err
	}
	var melt []int
	if req.Columns != nil {
		if melt, err = t.cols(req.Columns); err != nil {
			return nil, err
		}
	} else {
		for i := range t.columns {
			if !slices.Contains(ids, i) {
				melt = append(melt, i)
			}
		}
	}
	for _, m := range melt {
		if slices.Contains(ids, m) {
			return nil, requestErr(CodeInvalidRule, "column %q is both an id and unpivoted", t.columns[m])
		}
	}
	columns := slices.Concat(req.ID, []string{req.KeyName, req.ValueName})
	if err := distinctNames(columns); err != nil {
		return nil, err
	}
	drop := req.DropNulls.Or(false)
	out := make([][]string, 0, len(t.rows)*len(melt))
	backing := make([]string, 0, len(t.rows)*len(melt)*len(columns))
	for _, row := range t.rows {
		for _, m := range melt {
			v := cell(row, m)
			if drop && nulls.is(v) {
				continue
			}
			start := len(backing)
			for _, i := range ids {
				backing = append(backing, cell(row, i))
			}
			backing = append(backing, t.columns[m], v)
			out = append(out, backing[start:len(backing):len(backing)])
		}
	}
	return &gen.TableResult{Table: gen.Table{Columns: columns, Rows: out}, Problems: []gen.RowProblem{}}, nil
}

func distinctNames(names []string) error {
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		if _, ok := seen[n]; ok {
			return requestErr(CodeColumnConflict, "output column %q appears twice", n)
		}
		seen[n] = struct{}{}
	}
	return nil
}

// SplitTable is splitTable of contract/openapi.yaml.
func SplitTable(req *gen.SplitRequest) (*gen.Split, error) {
	t, err := newTable(req.Table, false)
	if err != nil {
		return nil, err
	}
	n, byRows := req.RowsPerPart.Get()
	if byRows == (req.By != nil) {
		return nil, requestErr(CodeInvalidRule, "give exactly one of rows_per_part and by")
	}
	out := &gen.Split{Parts: []gen.Part{}}
	full := func(row []string) []string {
		if len(row) == len(t.columns) {
			return row
		}
		return append(slices.Clone(row), make([]string, len(t.columns)-len(row))...)
	}
	if byRows {
		cloned := false
		for i, row := range t.rows {
			if len(row) != len(t.columns) {
				if !cloned {
					t.rows, cloned = slices.Clone(t.rows), true
				}
				t.rows[i] = full(row)
			}
		}
		for start := 0; start < len(t.rows); start += n {
			out.Parts = append(out.Parts, gen.Part{Table: gen.Table{Columns: t.columns, Rows: t.rows[start:min(start+n, len(t.rows)):min(start+n, len(t.rows))]}})
		}
		return out, nil
	}
	by, err := t.cols(req.By)
	if err != nil {
		return nil, err
	}
	parts := map[string]int{}
	var buf []byte
	for _, row := range t.rows {
		buf = keyOf(row, by, buf)
		p, ok := parts[string(buf)]
		if !ok {
			p = len(out.Parts)
			parts[string(buf)] = p
			key := make([]string, len(by))
			for i, c := range by {
				key[i] = cell(row, c)
			}
			out.Parts = append(out.Parts, gen.Part{Key: key, Table: gen.Table{Columns: t.columns, Rows: [][]string{}}})
		}
		out.Parts[p].Table.Rows = append(out.Parts[p].Table.Rows, full(row))
	}
	return out, nil
}

// MergeTables is mergeTables of contract/openapi.yaml.
func MergeTables(req *gen.MergeRequest) (*gen.TableResult, error) {
	ts := make([]*table, len(req.Tables))
	for i, x := range req.Tables {
		t, err := newTable(x, false)
		if err != nil {
			return nil, err
		}
		ts[i] = t
	}
	if req.Mode == gen.MergeRequestModeAppend {
		return appendTables(ts, req.Columns.Or(gen.MergeRequestColumnsUnion))
	}
	if len(req.Keys) == 0 {
		return nil, requestErr(CodeInvalidRule, "join needs keys")
	}
	return joinTables(ts, req.Keys, req.How.Or(gen.MergeRequestHowInner))
}

func appendTables(ts []*table, mode gen.MergeRequestColumns) (*gen.TableResult, error) {
	var columns []string
	pos := map[string]int{}
	for _, t := range ts {
		for _, c := range t.columns {
			if _, ok := pos[c]; !ok {
				pos[c] = len(columns)
				columns = append(columns, c)
			}
		}
	}
	total := 0
	for _, t := range ts {
		if mode == gen.MergeRequestColumnsSame && len(t.columns) != len(columns) {
			return nil, requestErr(CodeColumnConflict, "the tables do not have the same columns")
		}
		total += len(t.rows)
	}
	out := make([][]string, 0, total)
	for _, t := range ts {
		same := len(t.columns) == len(columns)
		for i, c := range t.columns {
			same = same && pos[c] == i
		}
		for _, row := range t.rows {
			if same && len(row) == len(columns) {
				out = append(out, row)
				continue
			}
			o := make([]string, len(columns))
			for i, v := range row {
				o[pos[t.columns[i]]] = v
			}
			out = append(out, o)
		}
	}
	return &gen.TableResult{Table: gen.Table{Columns: columns, Rows: out}, Problems: []gen.RowProblem{}}, nil
}

func joinTables(ts []*table, keys []string, how gen.MergeRequestHow) (*gen.TableResult, error) {
	keyIdx := make([][]int, len(ts))
	others := make([][]int, len(ts))
	columns := slices.Clone(keys)
	for i, t := range ts {
		k, err := t.cols(keys)
		if err != nil {
			return nil, err
		}
		keyIdx[i] = k
		for c, name := range t.columns {
			if !slices.Contains(k, c) {
				others[i] = append(others[i], c)
				columns = append(columns, name)
			}
		}
	}
	if err := distinctNames(columns); err != nil {
		return nil, err
	}
	nk := len(keys)
	left := make([][]string, len(ts[0].rows))
	width := nk + len(others[0])
	for r, row := range ts[0].rows {
		o := make([]string, len(columns))
		for i, c := range keyIdx[0] {
			o[i] = cell(row, c)
		}
		for i, c := range others[0] {
			o[nk+i] = cell(row, c)
		}
		left[r] = o
	}
	leftKeys := make([]int, nk)
	for i := range leftKeys {
		leftKeys[i] = i
	}
	var buf []byte
	for ti := 1; ti < len(ts); ti++ {
		t := ts[ti]
		index := map[string][]int{}
		for r, row := range t.rows {
			buf = keyOf(row, keyIdx[ti], buf)
			index[string(buf)] = append(index[string(buf)], r)
		}
		matched := make([]bool, len(t.rows))
		next := make([][]string, 0, len(left))
		place := func(o []string, row []string) {
			for i, c := range others[ti] {
				o[width+i] = cell(row, c)
			}
		}
		for _, l := range left {
			buf = keyOf(l, leftKeys, buf)
			ms := index[string(buf)]
			if len(ms) == 0 {
				if how != gen.MergeRequestHowInner {
					next = append(next, l)
				}
				continue
			}
			for k, m := range ms {
				matched[m] = true
				o := l
				if k < len(ms)-1 {
					o = slices.Clone(l)
				}
				place(o, t.rows[m])
				next = append(next, o)
			}
		}
		if how == gen.MergeRequestHowFull {
			for r, row := range t.rows {
				if matched[r] {
					continue
				}
				o := make([]string, len(columns))
				for i, c := range keyIdx[ti] {
					o[i] = cell(row, c)
				}
				place(o, row)
				next = append(next, o)
			}
		}
		left = next
		width += len(others[ti])
	}
	return &gen.TableResult{Table: gen.Table{Columns: columns, Rows: left}, Problems: []gen.RowProblem{}}, nil
}
