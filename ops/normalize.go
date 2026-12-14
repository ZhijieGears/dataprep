package ops

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"

	"github.com/ZhijieGears/dataprep/gen"
)

type Converted struct {
	Text    string
	Problem string
}

// D1 is the rules of the D1 Gears that normalizeColumns of contract/openapi.yaml calls on distinct values.
type D1 interface {
	Units(ctx context.Context, s gen.UnitStep, values []string) ([]Converted, error)
	Dates(ctx context.Context, s gen.DateStep, values []string) ([]Converted, error)
}

// MaxBatch is the maxItems of the values of quantity's and calendar's requests (their contract/openapi.yaml).
const MaxBatch = 1000

type step struct {
	op     gen.StepOp
	caser  cases.Caser
	unit   gen.UnitStep
	date   gen.DateStep
	remote bool
}

func compileSteps(col string, steps []gen.Step) ([]step, error) {
	out := make([]step, len(steps))
	for i, s := range steps {
		st := step{op: s.Op}
		tag := language.Und
		if l, ok := s.Language.Get(); ok {
			t, err := language.Parse(l)
			if err != nil {
				return nil, requestErr(CodeInvalidRule, "column %q step %d: language %q: %v", col, i, l, err)
			}
			tag = t
		}
		switch s.Op {
		case gen.StepOpUpper:
			st.caser = cases.Upper(tag)
		case gen.StepOpLower:
			st.caser = cases.Lower(tag)
		case gen.StepOpTitle:
			st.caser = cases.Title(tag)
		case gen.StepOpUnit:
			u, ok := s.Unit.Get()
			if !ok {
				return nil, requestErr(CodeInvalidRule, "column %q step %d: unit needs its unit", col, i)
			}
			st.unit, st.remote = u, true
		case gen.StepOpDate:
			d, ok := s.Date.Get()
			if !ok {
				return nil, requestErr(CodeInvalidRule, "column %q step %d: date needs its date", col, i)
			}
			if msg := checkDate(d); msg != "" {
				return nil, requestErr(CodeInvalidRule, "column %q step %d: %s", col, i, msg)
			}
			st.date, st.remote = d, true
		case gen.StepOpTrim, gen.StepOpCollapseSpace, gen.StepOpNfc, gen.StepOpNfkc:
		}
		out[i] = st
	}
	return out, nil
}

// checkDate is which fields a date step has for its calendar: normalizeColumns of contract/openapi.yaml.
func checkDate(d gen.DateStep) string {
	if d.Calendar == gen.DateStepCalendarGregorian {
		if len(d.Formats) == 0 {
			return "the gregorian calendar needs formats"
		}
		return ""
	}
	switch {
	case !d.Locale.Set:
		return "the " + string(d.Calendar) + " calendar needs a locale"
	case len(d.Formats) > 0 || d.TwoDigitYearStart.Set:
		return "formats and two_digit_year_start are for the gregorian calendar only"
	}
	return ""
}

func collapse(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			in = true
			continue
		}
		if in && b.Len() > 0 {
			b.WriteByte(' ')
		}
		in = false
		b.WriteRune(r)
	}
	return b.String()
}

func (s *step) local(v string) string {
	switch s.op {
	case gen.StepOpTrim:
		return strings.TrimFunc(v, unicode.IsSpace)
	case gen.StepOpCollapseSpace:
		return collapse(v)
	case gen.StepOpNfc:
		return norm.NFC.String(v)
	case gen.StepOpNfkc:
		return norm.NFKC.String(v)
	case gen.StepOpUpper, gen.StepOpLower, gen.StepOpTitle:
		return s.caser.String(v)
	case gen.StepOpUnit, gen.StepOpDate:
	}
	panic("local step " + string(s.op))
}

// NormalizeColumns is normalizeColumns of contract/openapi.yaml.
func NormalizeColumns(ctx context.Context, req *gen.NormalizeRequest, d1 D1) (*gen.TableResult, error) {
	t, err := newTable(req.Table, false)
	if err != nil {
		return nil, err
	}
	nulls := newNulls(req.Nulls)
	type colSteps struct {
		col   int
		name  string
		steps []step
	}
	var work []colSteps
	touched := map[int]bool{}
	for _, c := range req.Columns {
		i, err := t.col(c.Column)
		if err != nil {
			return nil, err
		}
		if touched[i] {
			return nil, requestErr(CodeInvalidRule, "column %q has steps twice", c.Column)
		}
		touched[i] = true
		st, err := compileSteps(c.Column, c.Steps)
		if err != nil {
			return nil, err
		}
		work = append(work, colSteps{i, c.Column, st})
	}
	rows := make([][]string, len(t.rows))
	for r, row := range t.rows {
		if len(row) == len(t.columns) && len(work) == 0 {
			rows[r] = row
			continue
		}
		o := make([]string, len(t.columns))
		copy(o, row)
		rows[r] = o
	}
	out := &gen.TableResult{Table: gen.Table{Columns: t.columns, Rows: rows}, Problems: []gen.RowProblem{}}
	var probs []gen.RowProblem
	for _, w := range work {
		failed := map[int]bool{}
		for si, s := range w.steps {
			if !s.remote {
				for r, row := range rows {
					if !nulls.is(row[w.col]) && !failed[r] {
						row[w.col] = s.local(row[w.col])
					}
				}
				continue
			}
			distinct := map[string]int{}
			var values []string
			for r, row := range rows {
				v := row[w.col]
				if nulls.is(v) || failed[r] {
					continue
				}
				if _, ok := distinct[v]; !ok {
					distinct[v] = len(values)
					values = append(values, v)
				}
			}
			results := make([]Converted, 0, len(values))
			for start := 0; start < len(values); start += MaxBatch {
				part := values[start:min(start+MaxBatch, len(values))]
				var got []Converted
				var err error
				if s.op == gen.StepOpUnit {
					got, err = d1.Units(ctx, s.unit, part)
				} else {
					got, err = d1.Dates(ctx, s.date, part)
				}
				if err != nil {
					return nil, err
				}
				results = append(results, got...)
			}
			code := ProblemUnit
			if s.op == gen.StepOpDate {
				code = ProblemDate
			}
			for r, row := range rows {
				v := row[w.col]
				if nulls.is(v) || failed[r] {
					continue
				}
				res := results[distinct[v]]
				if res.Problem != "" {
					failed[r] = true
					probs = append(probs, gen.RowProblem{Row: r, Column: gen.NewOptString(w.name), Code: code, Value: gen.NewOptString(v), Rule: gen.NewOptInt(si), Detail: gen.NewOptString(res.Problem)})
					continue
				}
				row[w.col] = res.Text
			}
		}
	}
	slices.SortStableFunc(probs, func(a, b gen.RowProblem) int { return cmp.Compare(a.Row, b.Row) })
	out.Problems = append(out.Problems, probs...)
	return out, nil
}
