package ops

import (
	"cmp"
	"math"
	"math/big"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/ZhijieGears/dataprep/gen"
)

// ProfileColumns is profileColumns of contract/openapi.yaml.
func ProfileColumns(req *gen.ProfileRequest) (*gen.Profile, error) {
	t, err := newTable(req.Table, false)
	if err != nil {
		return nil, err
	}
	nulls := newNulls(req.Nulls)
	fence := parseDec(strconv.FormatFloat(req.Fence.Or(1.5), 'f', -1, 64)).num()
	out := &gen.Profile{Rows: len(t.rows), Columns: make([]gen.ColumnProfile, 0, len(t.columns))}
	for c, name := range t.columns {
		out.Columns = append(out.Columns, profileColumn(t.rows, c, name, nulls, req.Top.Or(5), fence, req.OutlierRows.Or(10)))
	}
	return out, nil
}

type seen struct {
	count, first int
}

func profileColumn(rows [][]string, c int, name string, nulls nullSet, top int, fence *num, outlierRows int) gen.ColumnProfile {
	p := gen.ColumnProfile{Name: name, Top: []gen.ValueCount{}}
	var counts typeCounts
	values := map[string]*seen{}
	var order []string
	for r, row := range rows {
		v := cell(row, c)
		if nulls.is(v) {
			p.Nulls++
			continue
		}
		counts.add(classify(v))
		n := utf8.RuneCountInString(v)
		if p.Count == 0 || n < p.MinLength.Value {
			p.MinLength = gen.NewOptInt(n)
		}
		if p.Count == 0 || n > p.MaxLength.Value {
			p.MaxLength = gen.NewOptInt(n)
		}
		p.Count++
		if s, ok := values[v]; ok {
			s.count++
			p.Duplicates++
		} else {
			values[v] = &seen{count: 1, first: r}
			order = append(order, v)
		}
	}
	p.Distinct = len(order)
	p.Type, _ = counts.infer(1)
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(values[b].count, values[a].count) })
	for _, v := range order[:min(top, len(order))] {
		p.Top = append(p.Top, gen.ValueCount{Value: v, Count: values[v].count})
	}
	if p.Type == TypeInteger || p.Type == TypeNumber {
		p.Numbers = gen.NewOptNumberProfile(numberProfile(rows, c, nulls, fence, outlierRows))
	}
	return p
}

type numCell struct {
	d   dec
	row int
}

func numberProfile(rows [][]string, c int, nulls nullSet, fence *num, outlierRows int) gen.NumberProfile {
	var cells []numCell
	var s, squares summer
	minI, maxI := 0, 0
	for r, row := range rows {
		v := cell(row, c)
		if nulls.is(v) {
			continue
		}
		d := parseDec(v)
		cells = append(cells, numCell{d, r})
		s.add(d)
		if k := len(cells) - 1; k > 0 {
			if cmpDec(d, cells[minI].d) < 0 {
				minI = k
			}
			if cmpDec(d, cells[maxI].d) > 0 {
				maxI = k
			}
		}
		x := d.num()
		squares.addNum(mulNum(x, x))
	}
	n := len(cells)
	sum := s.result()
	p := gen.NumberProfile{
		Min: cell(rows[cells[minI].row], c), Max: cell(rows[cells[maxI].row], c),
		Sum: sum.String(), OutlierRows: []int{},
	}
	if m := meanOf(sum, n); !math.IsInf(m, 0) {
		p.Mean = gen.NewOptFloat64(m)
	}
	if n > 1 {
		if sd := stddevOf(sum, squares.result(), n); !math.IsInf(sd, 0) {
			p.Stddev = gen.NewOptFloat64(sd)
		}
	}
	sorted := slices.Clone(cells)
	slices.SortStableFunc(sorted, func(a, b numCell) int { return cmpDec(a.d, b.d) })
	q1, med, q3 := quartile(sorted, 1), quartile(sorted, 2), quartile(sorted, 3)
	iqr := subNum(q3, q1)
	lower, upper := subNum(q1, mulNum(fence, iqr)), addNum(q3, mulNum(fence, iqr))
	p.Q1, p.Median, p.Q3 = q1.String(), med.String(), q3.String()
	p.LowerFence, p.UpperFence = lower.String(), upper.String()
	lo, hi := decOf(lower), decOf(upper)
	for _, x := range cells {
		if cmpDec(x.d, lo) < 0 || cmpDec(x.d, hi) > 0 {
			p.Outliers++
			if len(p.OutlierRows) < outlierRows {
				p.OutlierRows = append(p.OutlierRows, x.row)
			}
		}
	}
	return p
}

// meanOf and stddevOf round the exact mean and sample variance to float64 once, then take the square root
// (contract/openapi.yaml profileColumns: the same floating point for the same column, whatever the row order).
func meanOf(sum *num, n int) float64 {
	m := sum.rat()
	m.Quo(m, new(big.Rat).SetInt64(int64(n)))
	f, _ := m.Float64()
	return f
}

func stddevOf(sum, squares *num, n int) float64 {
	nn := new(big.Rat).SetInt64(int64(n))
	v := new(big.Rat).Mul(nn, squares.rat())
	s := sum.rat()
	v.Sub(v, s.Mul(s, s))
	v.Quo(v, new(big.Rat).SetInt64(int64(n)*int64(n-1)))
	f, _ := v.Float64()
	return math.Sqrt(f)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// quartile is quartile k of sorted by Hyndman and Fan type 7 (contract/openapi.yaml profileColumns), exactly: with
// h = (n-1)k/4 = j + r/4, it is x[j] + r/4 × (x[j+1] - x[j]).
func quartile(sorted []numCell, k int) *num {
	h := (len(sorted) - 1) * k
	j, r := h/4, h%4
	a := sorted[j].d.num()
	if r == 0 {
		return a
	}
	b := sorted[j+1].d.num()
	four := &num{}
	four.c.SetInt64(4)
	rr := &num{}
	rr.c.SetInt64(int64(r))
	q4 := addNum(mulNum(four, a), mulNum(rr, subNum(b, a)))
	quarter := &num{e: -2}
	quarter.c.SetInt64(25)
	return mulNum(q4, quarter)
}
