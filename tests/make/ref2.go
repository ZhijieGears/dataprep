package main

import (
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The reference of mapTable in contract/openapi.yaml.

type outCol struct {
	name, from string
	join       []string
	sep        string
	value      *string
	def        *string
	codes      [][2]string
	unmapped   string
}

func refMap(columns []string, rows [][]string, outs []outCol, nulls []string) m {
	col := func(name string) int { return slices.Index(columns, name) }
	names := []string{}
	for _, o := range outs {
		names = append(names, o.name)
	}
	out := [][]string{}
	problems := []any{}
	for ri, row := range rows {
		var o []string
		for _, c := range outs {
			var v string
			switch {
			case c.value != nil:
				v = *c.value
			case c.join != nil:
				var parts []string
				for _, j := range c.join {
					if x := at(row, col(j)); !isNull(x, nulls) {
						parts = append(parts, x)
					}
				}
				sep := c.sep
				if sep == "" {
					sep = " "
				}
				v = strings.Join(parts, sep)
			default:
				v = at(row, col(c.from))
			}
			if isNull(v, nulls) {
				if c.def != nil {
					v = *c.def
				}
			} else if c.codes != nil {
				i := slices.IndexFunc(c.codes, func(k [2]string) bool { return k[0] == v })
				switch {
				case i >= 0:
					v = c.codes[i][1]
				case c.unmapped == "empty":
					v = ""
				case c.unmapped == "problem":
					problems = append(problems, m{"row": ri, "column": c.name, "code": "unmapped", "value": v})
				}
			}
			o = append(o, v)
		}
		out = append(out, o)
	}
	return m{"table": table(names, out...), "problems": problems}
}

// The reference of normalizeColumns in contract/openapi.yaml.

type stepReq struct {
	op       string
	language string
	from, to string
	calendar string
	layouts  []string // gregorian: the formats of the request, in their order, as Go 1.27.5 time.Layout writes them
}

type colSteps struct {
	column string
	steps  []stepReq
}

// unitFactors are the factors to the base unit of CLDR 48's units.xml (https://github.com/unicode-org/cldr/blob/main/common/supplemental/units.xml):
// foot 0.3048 m, inch 0.0254 m, pound 0.45359237 kg; jin-cn is 0.5 kg, the 市斤 of quantity v0.2.0's units package.
var unitFactors = map[string]struct {
	base   string
	factor string
}{
	"meter": {"meter", "1"}, "centimeter": {"meter", "0.01"}, "foot": {"meter", "0.3048"}, "inch": {"meter", "0.0254"},
	"kilogram": {"kilogram", "1"}, "gram": {"kilogram", "0.001"}, "pound": {"kilogram", "0.45359237"}, "jin-cn": {"kilogram", "0.5"},
}

var reQuantity = regexp.MustCompile(`^([+-]?[0-9.]+) ([a-z-]+)$`)

// convertUnit is convertUnits and calculateQuantities of quantity v0.2.0 on one value.
func convertUnit(v, from, to string) (string, string) {
	t, ok := unitFactors[to]
	if !ok {
		return "", "unknown_unit"
	}
	total := new(big.Rat)
	terms := []string{v}
	if from == "" {
		terms = strings.Split(v, " + ")
	}
	for _, term := range terms {
		num, unit := term, from
		if from == "" {
			g := reQuantity.FindStringSubmatch(term)
			if g == nil {
				return "", "not_an_expression"
			}
			num, unit = g[1], g[2]
		} else if !reads(num, "number") {
			return "", "not_a_number"
		}
		f, ok := unitFactors[unit]
		if !ok {
			return "", "unknown_unit"
		}
		if f.base != t.base {
			return "", "incompatible_units"
		}
		x := rat(num)
		total.Add(total, x.Mul(x, rat(f.factor)))
	}
	return plain(total.Quo(total, rat(t.factor))), ""
}

// The Gregorian year of year 1 of the Japanese eras and of the Minguo calendar (https://en.wikipedia.org/wiki/Japanese_era_name,
// https://en.wikipedia.org/wiki/Minguo_calendar).
var (
	reJapanese = regexp.MustCompile(`^(令和|平成|昭和)([0-9]+|元)年([0-9]+)月([0-9]+)日$`)
	japanEras  = map[string]int{"令和": 2019, "平成": 1989, "昭和": 1926}
	reMinguo   = regexp.MustCompile(`^民國([0-9]+)(?:年([0-9]+)月([0-9]+)日|/([0-9]+)/([0-9]+))$`)
)

// parseDate is parseCalendarDate of calendar v0.14.0 on one value, for the japanese calendar in ja and the roc calendar in
// zh-Hant-TW: the long format, and for roc also the short one.
func parseDate(v, calendar string) (string, string) {
	switch calendar {
	case "japanese":
		if g := reJapanese.FindStringSubmatch(v); g != nil {
			y := 1
			if g[2] != "元" {
				y = atoi(g[2])
			}
			return fmt.Sprintf("%04d-%02d-%02d", japanEras[g[1]]+y-1, atoi(g[3]), atoi(g[4])), ""
		}
	case "roc":
		if g := reMinguo.FindStringSubmatch(v); g != nil {
			mo, d := g[2], g[3]
			if mo == "" {
				mo, d = g[4], g[5]
			}
			return fmt.Sprintf("%04d-%02d-%02d", 1911+atoi(g[1]), atoi(mo), atoi(d)), ""
		}
	}
	return "", "date"
}

// parseGregorian is parseDateText of calendar v0.14.0 on one value, for formats that Go's time.Parse reads the same:
// each layout answers in the form of what it reads, and layouts that answer differently leave the value incomplete.
func parseGregorian(v string, layouts []string) (string, string) {
	got, problem := "", "pattern"
	for _, l := range layouts {
		t, err := time.Parse(l, v)
		if err != nil {
			if strings.HasSuffix(err.Error(), ": day out of range") {
				problem = "day"
			}
			continue
		}
		form := "2006-01-02"
		if strings.Contains(l, "15") {
			form += "T15:04:05"
			if strings.Contains(l, "07") {
				form += "-07:00"
			}
			if !strings.Contains(l, "2006") {
				form = "15:04:05"
			}
		}
		if s := t.Format(form); got == "" {
			got = s
		} else if got != s {
			return "", "incomplete"
		}
	}
	if got == "" {
		return "", problem
	}
	return got, ""
}

func titleWords(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start {
				b.WriteRune(unicode.ToTitle(r))
			} else {
				b.WriteRune(unicode.ToLower(r))
			}
			start = false
			continue
		}
		start = true
		b.WriteRune(r)
	}
	return b.String()
}

func applyLocal(s stepReq, v string) string {
	switch s.op {
	case "trim":
		return trimWS(v)
	case "collapse_space":
		return strings.Join(strings.FieldsFunc(v, func(r rune) bool { return unicode.Is(unicode.White_Space, r) }), " ")
	case "nfc":
		return norm.NFC.String(v)
	case "nfkc":
		return norm.NFKC.String(v)
	case "upper":
		if s.language == "tr" {
			return strings.ToUpperSpecial(unicode.TurkishCase, v)
		}
		return strings.ToUpper(v)
	case "lower":
		if s.language == "tr" {
			return strings.ToLowerSpecial(unicode.TurkishCase, v)
		}
		return strings.ToLower(v)
	case "title":
		return titleWords(v)
	}
	panic(s.op)
}

func refNormalize(columns []string, rows [][]string, work []colSteps, nulls []string) m {
	out := make([][]string, len(rows))
	for i, row := range rows {
		out[i] = make([]string, len(columns))
		copy(out[i], row)
	}
	type found struct {
		row, order int
		p          m
	}
	var all []found
	for wi, w := range work {
		c := slices.Index(columns, w.column)
		failed := map[int]bool{}
		for si, s := range w.steps {
			for ri, row := range out {
				v := row[c]
				if isNull(v, nulls) || failed[ri] {
					continue
				}
				var got, problem string
				code := ""
				switch s.op {
				case "unit":
					got, problem = convertUnit(v, s.from, s.to)
					code = "unit"
				case "date":
					if s.calendar == "gregorian" {
						got, problem = parseGregorian(v, s.layouts)
					} else {
						got, problem = parseDate(v, s.calendar)
					}
					code = "date"
				default:
					row[c] = applyLocal(s, v)
					continue
				}
				if problem != "" {
					failed[ri] = true
					all = append(all, found{ri, wi, m{"row": ri, "column": w.column, "code": code, "value": v, "rule": si, "detail": problem}})
					continue
				}
				row[c] = got
			}
		}
	}
	slices.SortStableFunc(all, func(a, b found) int {
		if a.row != b.row {
			return a.row - b.row
		}
		return a.order - b.order
	})
	problems := []any{}
	for _, f := range all {
		problems = append(problems, f.p)
	}
	return m{"table": table(columns, out...), "problems": problems}
}

// The reference of pivotTable and unpivotTable in contract/openapi.yaml.

type pivotReq struct {
	columns    []string
	rows       [][]string
	index      []string
	key, value string
	aggregate  string
	fill       string
	nulls      []string
}

func refPivot(q pivotReq) m {
	if q.aggregate == "" {
		q.aggregate = "none"
	}
	col := func(name string) int { return slices.Index(q.columns, name) }
	type entry struct {
		rows []int
	}
	var groups [][]string
	var keys []string
	cells := map[string]*entry{}
	problems := []any{}
	for ri, row := range q.rows {
		k := at(row, col(q.key))
		if isNull(k, q.nulls) {
			problems = append(problems, m{"row": ri, "column": q.key, "code": "empty_key", "value": k})
			continue
		}
		var g []string
		for _, i := range q.index {
			g = append(g, at(row, col(i)))
		}
		if !slices.ContainsFunc(groups, func(x []string) bool { return slices.Equal(x, g) }) {
			groups = append(groups, g)
		}
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
		id := fmt.Sprintf("%q/%q", g, k)
		e := cells[id]
		if e == nil {
			e = &entry{}
			cells[id] = e
		}
		v := at(row, col(q.value))
		switch q.aggregate {
		case "none":
			if len(e.rows) > 0 {
				problems = append(problems, m{"row": ri, "column": q.value, "code": "duplicate", "value": v, "first_row": e.rows[0]})
				continue
			}
		case "sum", "min", "max":
			if !isNull(v, q.nulls) && !reads(v, "number") {
				problems = append(problems, m{"row": ri, "column": q.value, "code": "not_a_number", "value": v})
			}
		}
		e.rows = append(e.rows, ri)
	}
	out := [][]string{}
	for _, g := range groups {
		o := slices.Clone(g)
		for _, k := range keys {
			e := cells[fmt.Sprintf("%q/%q", g, k)]
			v := q.fill
			if e != nil {
				var vals []string
				for _, ri := range e.rows {
					vals = append(vals, at(q.rows[ri], col(q.value)))
				}
				var nums []string
				for _, x := range vals {
					if !isNull(x, q.nulls) && reads(x, "number") {
						nums = append(nums, x)
					}
				}
				switch q.aggregate {
				case "none", "first":
					v = vals[0]
				case "last":
					v = vals[len(vals)-1]
				case "count":
					n := 0
					for _, x := range vals {
						if !isNull(x, q.nulls) {
							n++
						}
					}
					v = strconv.Itoa(n)
				case "sum":
					if len(nums) > 0 {
						s := new(big.Rat)
						for _, x := range nums {
							s.Add(s, rat(x))
						}
						v = plain(s)
					}
				case "min", "max":
					if len(nums) > 0 {
						best := nums[0]
						for _, x := range nums[1:] {
							c := rat(x).Cmp(rat(best))
							if (q.aggregate == "min" && c < 0) || (q.aggregate == "max" && c > 0) {
								best = x
							}
						}
						v = best
					}
				}
			}
			o = append(o, v)
		}
		out = append(out, o)
	}
	return m{"table": table(slices.Concat(q.index, keys), out...), "problems": problems}
}

type unpivotReq struct {
	columns            []string
	rows               [][]string
	id, melt           []string
	keyName, valueName string
	dropNulls          bool
	nulls              []string
}

func refUnpivot(q unpivotReq) m {
	col := func(name string) int { return slices.Index(q.columns, name) }
	melt := q.melt
	if melt == nil {
		for _, c := range q.columns {
			if !slices.Contains(q.id, c) {
				melt = append(melt, c)
			}
		}
	}
	out := [][]string{}
	for _, row := range q.rows {
		for _, c := range melt {
			v := at(row, col(c))
			if q.dropNulls && isNull(v, q.nulls) {
				continue
			}
			var o []string
			for _, i := range q.id {
				o = append(o, at(row, col(i)))
			}
			out = append(out, append(o, c, v))
		}
	}
	return m{"table": table(slices.Concat(q.id, []string{q.keyName, q.valueName}), out...), "problems": []any{}}
}

// The reference of splitTable and mergeTables in contract/openapi.yaml.

func refSplit(columns []string, given [][]string, perPart int, by []string) m {
	rows := make([][]string, len(given))
	for i, row := range given {
		rows[i] = make([]string, len(columns))
		copy(rows[i], row)
	}
	parts := []any{}
	if perPart > 0 {
		for i := 0; i < len(rows); i += perPart {
			parts = append(parts, m{"table": table(columns, rows[i:min(i+perPart, len(rows))]...)})
		}
		return m{"parts": parts}
	}
	var keys [][]string
	var members [][][]string
	for _, row := range rows {
		var k []string
		for _, b := range by {
			k = append(k, at(row, slices.Index(columns, b)))
		}
		i := slices.IndexFunc(keys, func(x []string) bool { return slices.Equal(x, k) })
		if i < 0 {
			i = len(keys)
			keys = append(keys, k)
			members = append(members, nil)
		}
		members[i] = append(members[i], row)
	}
	for i, k := range keys {
		parts = append(parts, m{"key": k, "table": table(columns, members[i]...)})
	}
	return m{"parts": parts}
}

type tbl struct {
	columns []string
	rows    [][]string
}

func refAppend(ts []tbl) m {
	var columns []string
	for _, t := range ts {
		for _, c := range t.columns {
			if !slices.Contains(columns, c) {
				columns = append(columns, c)
			}
		}
	}
	out := [][]string{}
	for _, t := range ts {
		for _, row := range t.rows {
			o := make([]string, len(columns))
			for i, c := range t.columns {
				o[slices.Index(columns, c)] = at(row, i)
			}
			out = append(out, o)
		}
	}
	return m{"table": table(columns, out...), "problems": []any{}}
}

func refJoin(ts []tbl, keys []string, how string) m {
	columns := slices.Clone(keys)
	for _, t := range ts {
		for _, c := range t.columns {
			if !slices.Contains(keys, c) {
				columns = append(columns, c)
			}
		}
	}
	type record map[string]string
	rec := func(t tbl, row []string) record {
		r := record{}
		for i, c := range t.columns {
			r[c] = at(row, i)
		}
		return r
	}
	keyOf := func(r record) string {
		var k []string
		for _, c := range keys {
			k = append(k, r[c])
		}
		return fmt.Sprintf("%q", k)
	}
	var left []record
	for _, row := range ts[0].rows {
		left = append(left, rec(ts[0], row))
	}
	for _, t := range ts[1:] {
		var right []record
		for _, row := range t.rows {
			right = append(right, rec(t, row))
		}
		used := make([]bool, len(right))
		var next []record
		for _, l := range left {
			found := false
			for j, rr := range right {
				if keyOf(l) != keyOf(rr) {
					continue
				}
				found, used[j] = true, true
				n := record{}
				for k, v := range l {
					n[k] = v
				}
				for k, v := range rr {
					n[k] = v
				}
				next = append(next, n)
			}
			if !found && how != "inner" {
				next = append(next, l)
			}
		}
		if how == "full" {
			for j, rr := range right {
				if !used[j] {
					next = append(next, rr)
				}
			}
		}
		left = next
	}
	out := [][]string{}
	for _, l := range left {
		var o []string
		for _, c := range columns {
			o = append(o, l[c])
		}
		out = append(out, o)
	}
	return m{"table": table(columns, out...), "problems": []any{}}
}
