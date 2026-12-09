package ops

import (
	"strings"

	"github.com/ZhijieGears/dataprep/gen"
)

type outColumn struct {
	name     string
	from     int
	join     []int
	sep      string
	value    *string
	def      *string
	codes    map[string]string
	unmapped gen.OutputColumnUnmapped
}

// MapTable is mapTable of contract/openapi.yaml.
func MapTable(req *gen.MapRequest) (*gen.TableResult, error) {
	t, err := newTable(req.Table, false)
	if err != nil {
		return nil, err
	}
	nulls := newNulls(req.Nulls)
	cols := make([]outColumn, len(req.Columns))
	names := make([]string, len(req.Columns))
	used := make(map[string]struct{}, len(req.Columns))
	for i, c := range req.Columns {
		if _, ok := used[c.Name]; ok {
			return nil, requestErr(CodeColumnConflict, "output column %q appears twice", c.Name)
		}
		used[c.Name] = struct{}{}
		names[i] = c.Name
		oc := outColumn{name: c.Name, from: -1, unmapped: c.Unmapped.Or(gen.OutputColumnUnmappedKeep)}
		n := 0
		if f, ok := c.From.Get(); ok {
			n++
			if oc.from, err = t.col(f); err != nil {
				return nil, err
			}
		}
		if j, ok := c.Join.Get(); ok {
			n++
			if oc.join, err = t.cols(j.Columns); err != nil {
				return nil, err
			}
			oc.sep = j.Separator.Or(" ")
		}
		if v, ok := c.Value.Get(); ok {
			n++
			oc.value = &v
		}
		if n != 1 {
			return nil, requestErr(CodeInvalidRule, "output column %q needs exactly one of from, join and value", c.Name)
		}
		if d, ok := c.Default.Get(); ok {
			oc.def = &d
		}
		if c.Codes != nil {
			oc.codes = make(map[string]string, len(c.Codes))
			for _, k := range c.Codes {
				if _, ok := oc.codes[k.From]; !ok {
					oc.codes[k.From] = k.To
				}
			}
		}
		cols[i] = oc
	}
	out := &gen.TableResult{Table: gen.Table{Columns: names, Rows: make([][]string, len(t.rows))}, Problems: []gen.RowProblem{}}
	var b strings.Builder
	for r, row := range t.rows {
		o := make([]string, len(cols))
		for i := range cols {
			oc := &cols[i]
			var v string
			switch {
			case oc.value != nil:
				v = *oc.value
			case oc.join != nil:
				b.Reset()
				k := 0
				for _, j := range oc.join {
					x := cell(row, j)
					if nulls.is(x) {
						continue
					}
					if k > 0 {
						b.WriteString(oc.sep)
					}
					b.WriteString(x)
					k++
				}
				v = b.String()
			default:
				v = cell(row, oc.from)
			}
			if nulls.is(v) {
				if oc.def != nil {
					v = *oc.def
				}
			} else if oc.codes != nil {
				if to, ok := oc.codes[v]; ok {
					v = to
				} else {
					switch oc.unmapped {
					case gen.OutputColumnUnmappedEmpty:
						v = ""
					case gen.OutputColumnUnmappedKeep:
					case gen.OutputColumnUnmappedProblem:
						out.Problems = append(out.Problems, gen.RowProblem{Row: r, Column: gen.NewOptString(oc.name), Code: ProblemUnmapped, Value: gen.NewOptString(v)})
					}
				}
			}
			o[i] = v
		}
		out.Table.Rows[r] = o
	}
	return out, nil
}
