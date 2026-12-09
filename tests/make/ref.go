package main

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The lexical forms of contract/openapi.yaml, written as regular expressions.
var (
	reBool     = regexp.MustCompile(`^(true|True|TRUE|false|False|FALSE)$`)
	reInt      = regexp.MustCompile(`^[+-]?[0-9]+$`)
	reNum      = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]{1,4})?$`)
	reDate     = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})$`)
	reTime     = regexp.MustCompile(`^([0-9]{2}):([0-9]{2}):([0-9]{2})(\.[0-9]+)?(Z|[+-]([0-9]{2}):([0-9]{2}))?$`)
	reDatetime = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2})[T ](.*)$`)
)

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func refDate(s string) bool {
	g := reDate.FindStringSubmatch(s)
	if g == nil {
		return false
	}
	y, mo, d := atoi(g[1]), atoi(g[2]), atoi(g[3])
	if y < 1 || mo < 1 || mo > 12 || d < 1 {
		return false
	}
	t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
	return t.Day() == d && int(t.Month()) == mo
}

func refTime(s string) bool {
	g := reTime.FindStringSubmatch(s)
	if g == nil {
		return false
	}
	if atoi(g[1]) > 23 || atoi(g[2]) > 59 || atoi(g[3]) > 59 {
		return false
	}
	return g[6] == "" || (atoi(g[6]) <= 23 && atoi(g[7]) <= 59)
}

func refDatetime(s string) bool {
	g := reDatetime.FindStringSubmatch(s)
	return g != nil && refDate(g[1]) && refTime(g[2])
}

func reads(s, typ string) bool {
	switch typ {
	case "boolean":
		return reBool.MatchString(s)
	case "integer":
		return reInt.MatchString(s)
	case "number":
		return reNum.MatchString(s)
	case "date":
		return refDate(s)
	case "datetime":
		return refDatetime(s)
	case "time":
		return refTime(s)
	case "string":
		return true
	}
	panic(typ)
}

var typeOrder = []string{"boolean", "integer", "number", "date", "datetime", "time"}

func inferType(cells []string, threshold float64) string {
	if len(cells) == 0 {
		return "empty"
	}
	for _, t := range typeOrder {
		n := 0
		for _, c := range cells {
			if reads(c, t) {
				n++
			}
		}
		if float64(n)/float64(len(cells)) >= threshold {
			return t
		}
	}
	return "string"
}

func isNull(c string, nulls []string) bool {
	if nulls == nil {
		return c == ""
	}
	return slices.Contains(nulls, c)
}

func blankText(s string) bool { return strings.TrimSpace(strings.Map(spaceToBlank, s)) == "" }

func spaceToBlank(r rune) rune {
	if unicode.Is(unicode.White_Space, r) {
		return ' '
	}
	return r
}

func trimWS(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.Is(unicode.White_Space, r) })
}

func at(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

func rat(s string) *big.Rat {
	x, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return x
}

// plain writes a rational with a terminating decimal expansion as contract/openapi.yaml says: no exponent, no
// trailing zeros after the point, 0 for zero.
func plain(x *big.Rat) string {
	if x.IsInt() {
		return x.Num().String()
	}
	for k := 1; k < 10000; k++ {
		s := x.FloatString(k)
		if back, _ := new(big.Rat).SetString(s); back.Cmp(x) == 0 {
			return strings.TrimRight(s, "0")
		}
	}
	panic(x)
}

// The reference of detectLayout in contract/openapi.yaml.

type layoutReq struct {
	rows      [][]string
	scan      int
	threshold float64
	join      string
	nulls     []string
}

func countNonBlank(row []string) int {
	n := 0
	for _, c := range row {
		if !blankText(c) {
			n++
		}
	}
	return n
}

func refLayout(q layoutReq) m {
	if q.scan == 0 {
		q.scan = 50
	}
	if q.join == "" {
		q.join = " "
	}
	if q.threshold == 0 {
		q.threshold = 1
	}
	rows := q.rows
	scan := min(q.scan, len(rows))
	w := 0
	for i := range scan {
		w = max(w, countNonBlank(rows[i]))
	}
	need := (w + 1) / 2
	typed := func(c string) bool {
		for _, t := range typeOrder {
			if reads(c, t) {
				return true
			}
		}
		return false
	}
	lastCell := func(row []string) int {
		n := 0
		for i, c := range row {
			if !blankText(c) {
				n = i + 1
			}
		}
		return n
	}
	upper := func(u, h []string) bool {
		if countNonBlank(u) < 2 || lastCell(u) > lastCell(h) {
			return false
		}
		group := false
		for j, c := range u {
			if blankText(c) {
				continue
			}
			if typed(c) {
				return false
			}
			if j+1 < lastCell(h) && blankText(at(u, j+1)) && !blankText(h[j+1]) {
				group = true
			}
		}
		return group
	}
	qualifies := func(row []string) bool { return w > 0 && countNonBlank(row) >= need }
	h := -1
	for i := range scan {
		if qualifies(rows[i]) {
			h = i
			break
		}
	}
	for h >= 0 && h+1 < scan && qualifies(rows[h+1]) && upper(rows[h], rows[h+1]) {
		textual := true
		for _, c := range rows[h+1] {
			if !blankText(c) && typed(c) {
				textual = false
			}
		}
		if !textual {
			break
		}
		h++
	}
	headerRows := []int{}
	dataStart := 0
	if h >= 0 {
		dataVotes, headerVotes := 0, 0
		for c, v := range rows[h] {
			if blankText(v) {
				continue
			}
			var below []string
			for i := h + 1; i < scan; i++ {
				if countNonBlank(rows[i]) == 0 {
					continue
				}
				if x := at(rows[i], c); !isNull(x, q.nulls) {
					below = append(below, x)
				}
			}
			t := inferType(below, 1)
			if t == "string" || t == "empty" {
				continue
			}
			if reads(v, t) {
				dataVotes++
			} else {
				headerVotes++
			}
		}
		if dataVotes > 0 && headerVotes == 0 {
			dataStart = h
		} else {
			top := h
			for top > 0 && upper(rows[top-1], rows[h]) {
				top--
			}
			for i := top; i <= h; i++ {
				headerRows = append(headerRows, i)
			}
			dataStart = h + 1
		}
	}
	last := -1
	for i := dataStart; i < len(rows); i++ {
		if countNonBlank(rows[i]) > 0 {
			last = i
		}
	}
	dataEnd := dataStart
	if last >= 0 {
		lastBlank := -1
		for i := dataStart; i < last; i++ {
			if countNonBlank(rows[i]) == 0 {
				lastBlank = i
			}
		}
		end := last
		if lastBlank >= 0 {
			allNotes := true
			for i := lastBlank + 1; i <= last; i++ {
				if countNonBlank(rows[i]) >= need {
					allNotes = false
				}
			}
			if allNotes {
				end = -1
				for i := dataStart; i < lastBlank; i++ {
					if countNonBlank(rows[i]) > 0 {
						end = i
					}
				}
			}
		}
		dataEnd = max(end+1, dataStart)
	}
	blank := []int{}
	var data []int
	for i := dataStart; i < dataEnd; i++ {
		if countNonBlank(rows[i]) == 0 {
			blank = append(blank, i)
		} else {
			data = append(data, i)
		}
	}
	totalRows := []int{}
	since := dataStart
	for _, t := range data {
		if t != dataEnd-1 && countNonBlank(rows[t+1]) != 0 {
			continue
		}
		var above []int
		for _, d := range data {
			if d >= since && d < t && !slices.Contains(totalRows, d) {
				above = append(above, d)
			}
		}
		if len(above) < 2 {
			continue
		}
		numbers, equal := 0, true
		for c, v := range rows[t] {
			if !reads(v, "number") {
				continue
			}
			numbers++
			sum := new(big.Rat)
			for _, d := range above {
				if x := at(rows[d], c); reads(x, "number") {
					sum.Add(sum, rat(x))
				}
			}
			if sum.Cmp(rat(v)) != 0 {
				equal = false
			}
		}
		if numbers > 0 && equal {
			totalRows = append(totalRows, t)
			since = t + 1
		}
	}
	var dataRows []int
	for _, d := range data {
		if !slices.Contains(totalRows, d) {
			dataRows = append(dataRows, d)
		}
	}
	ncols := 0
	for _, i := range slices.Concat(headerRows, dataRows) {
		ncols = max(ncols, lastCell(rows[i]))
	}
	names := make([]string, ncols)
	if len(headerRows) > 0 {
		for c := range ncols {
			var parts []string
			for _, hr := range headerRows[:len(headerRows)-1] {
				label := ""
				for j := 0; j <= c; j++ {
					if v := trimWS(at(rows[hr], j)); v != "" {
						label = v
					}
				}
				if label != "" {
					parts = append(parts, label)
				}
			}
			if v := trimWS(at(rows[headerRows[len(headerRows)-1]], c)); v != "" {
				parts = append(parts, v)
			}
			names[c] = strings.Join(parts, q.join)
		}
	}
	var taken []string
	columns := []any{}
	for c := range ncols {
		n := names[c]
		if n == "" {
			n = fmt.Sprintf("column_%d", c+1)
		}
		if slices.Contains(taken, n) {
			k := 2
			for slices.Contains(taken, fmt.Sprintf("%s_%d", n, k)) {
				k++
			}
			n = fmt.Sprintf("%s_%d", n, k)
		}
		taken = append(taken, n)
		var nonNull []string
		nulls := 0
		for _, d := range dataRows {
			if x := at(rows[d], c); isNull(x, q.nulls) {
				nulls++
			} else {
				nonNull = append(nonNull, x)
			}
		}
		t := inferType(nonNull, q.threshold)
		col := m{"index": c, "name": n, "type": t, "nulls": nulls, "mismatches": 0}
		if t != "string" && t != "empty" {
			var mis []int
			count := 0
			for _, d := range dataRows {
				x := at(rows[d], c)
				if isNull(x, q.nulls) || reads(x, t) || (t == "number" && reads(x, "integer")) {
					continue
				}
				count++
				if len(mis) < 10 {
					mis = append(mis, d)
				}
			}
			col["mismatches"] = count
			if count > 0 {
				col["mismatch_rows"] = mis
			}
		}
		columns = append(columns, col)
	}
	return m{"header_rows": headerRows, "data_start": dataStart, "data_end": dataEnd, "blank_rows": blank, "total_rows": totalRows, "columns": columns}
}

// The reference of profileColumns in contract/openapi.yaml.

type profileReq struct {
	columns     []string
	rows        [][]string
	nulls       []string
	top         int
	fence       string
	outlierRows int
}

func refProfile(q profileReq) m {
	if q.fence == "" {
		q.fence = "1.5"
	}
	out := []any{}
	for c, name := range q.columns {
		var values []string
		var rowsOf []int
		nulls := 0
		for i, row := range q.rows {
			x := at(row, c)
			if isNull(x, q.nulls) {
				nulls++
				continue
			}
			values = append(values, x)
			rowsOf = append(rowsOf, i)
		}
		var distinct []string
		counts := map[string]int{}
		for _, v := range values {
			if counts[v] == 0 {
				distinct = append(distinct, v)
			}
			counts[v]++
		}
		ranked := slices.Clone(distinct)
		slices.SortStableFunc(ranked, func(a, b string) int { return counts[b] - counts[a] })
		top := []any{}
		for _, v := range ranked[:min(q.top, len(ranked))] {
			top = append(top, m{"value": v, "count": counts[v]})
		}
		t := inferType(values, 1)
		p := m{"name": name, "type": t, "count": len(values), "nulls": nulls, "distinct": len(distinct), "duplicates": len(values) - len(distinct), "top": top}
		if len(values) > 0 {
			lo, hi := math.MaxInt, 0
			for _, v := range values {
				lo, hi = min(lo, utf8.RuneCountInString(v)), max(hi, utf8.RuneCountInString(v))
			}
			p["min_length"], p["max_length"] = lo, hi
		}
		if t == "integer" || t == "number" {
			p["numbers"] = refNumbers(values, rowsOf, q.fence, q.outlierRows)
		}
		out = append(out, p)
	}
	return m{"rows": len(q.rows), "columns": out}
}

func refNumbers(values []string, rowsOf []int, fence string, outlierRows int) m {
	nums := make([]*big.Rat, len(values))
	sum := new(big.Rat)
	minI, maxI := 0, 0
	for i, v := range values {
		nums[i] = rat(v)
		sum.Add(sum, nums[i])
		if nums[i].Cmp(nums[minI]) < 0 {
			minI = i
		}
		if nums[i].Cmp(nums[maxI]) > 0 {
			maxI = i
		}
	}
	n := len(nums)
	meanRat := new(big.Rat).Quo(sum, big.NewRat(int64(n), 1))
	mean, _ := meanRat.Float64()
	sorted := slices.Clone(nums)
	slices.SortStableFunc(sorted, func(a, b *big.Rat) int { return a.Cmp(b) })
	// Hyndman and Fan type 7 (1996): h = (n-1)p, x[floor h] + (h - floor h)(x[floor h + 1] - x[floor h]).
	quantile := func(p *big.Rat) *big.Rat {
		h := new(big.Rat).Mul(big.NewRat(int64(n-1), 1), p)
		j := new(big.Int).Quo(h.Num(), h.Denom()).Int64()
		g := new(big.Rat).Sub(h, big.NewRat(j, 1))
		q := new(big.Rat).Set(sorted[j])
		if g.Sign() != 0 {
			d := new(big.Rat).Sub(sorted[j+1], sorted[j])
			q.Add(q, d.Mul(d, g))
		}
		return q
	}
	q1, med, q3 := quantile(big.NewRat(1, 4)), quantile(big.NewRat(1, 2)), quantile(big.NewRat(3, 4))
	iqr := new(big.Rat).Sub(q3, q1)
	k := rat(fence)
	lower := new(big.Rat).Sub(q1, new(big.Rat).Mul(k, iqr))
	upper := new(big.Rat).Add(q3, new(big.Rat).Mul(k, iqr))
	outRows := []int{}
	count := 0
	for i, x := range nums {
		if x.Cmp(lower) < 0 || x.Cmp(upper) > 0 {
			count++
			if len(outRows) < outlierRows {
				outRows = append(outRows, rowsOf[i])
			}
		}
	}
	p := m{
		"min": values[minI], "max": values[maxI], "sum": plain(sum), "mean": mean,
		"q1": plain(q1), "median": plain(med), "q3": plain(q3), "lower_fence": plain(lower), "upper_fence": plain(upper),
		"outliers": count, "outlier_rows": outRows,
	}
	if n > 1 {
		// The sample variance exactly, sum((x - mean)^2) / (n - 1), rounded to float64 once (contract/openapi.yaml).
		ss := new(big.Rat)
		for _, x := range nums {
			d := new(big.Rat).Sub(x, meanRat)
			ss.Add(ss, d.Mul(d, d))
		}
		v, _ := ss.Quo(ss, big.NewRat(int64(n-1), 1)).Float64()
		p["stddev"] = math.Sqrt(v)
	}
	return p
}

// The reference of validateRows in contract/openapi.yaml.

type condition struct{ column, is, value string }

type ruleReq struct {
	column             string
	when               []condition
	typ                string
	required, unique   bool
	minimum, maximum   string
	minLength, maxLen  int
	pattern            string
	hasPattern         bool
	enum               []string
	hasMinimum, hasMax bool
}

type refReference struct {
	columns []string
	values  [][]string
}

type validateReq struct {
	columns     []string
	rows        [][]string
	rules       []ruleReq
	uniqueKeys  [][]string
	references  []refReference
	nulls       []string
	maxProblems int
}

func refValidate(q validateReq) m {
	if q.maxProblems == 0 {
		q.maxProblems = 1000
	}
	col := func(name string) int { return slices.Index(q.columns, name) }
	var all []m
	firstSeen := make([]map[string]int, len(q.rules))
	keySeen := make([]map[string]int, len(q.uniqueKeys))
	for i := range firstSeen {
		firstSeen[i] = map[string]int{}
	}
	for i := range keySeen {
		keySeen[i] = map[string]int{}
	}
	for ri, row := range q.rows {
		if len(row) < len(q.columns) {
			all = append(all, m{"row": ri, "code": "missing_cells"})
		}
		if len(row) > len(q.columns) {
			all = append(all, m{"row": ri, "code": "extra_cells"})
		}
		for k, ru := range q.rules {
			applies := true
			for _, w := range ru.when {
				v := at(row, col(w.column))
				switch w.is {
				case "present":
					applies = applies && !isNull(v, q.nulls)
				case "true":
					applies = applies && slices.Contains([]string{"true", "True", "TRUE"}, v)
				case "equals":
					applies = applies && v == w.value
				}
			}
			if !applies {
				continue
			}
			v := at(row, col(ru.column))
			p := func(code string) m {
				return m{"row": ri, "column": ru.column, "code": code, "value": v, "rule": k}
			}
			if isNull(v, q.nulls) {
				if ru.required {
					all = append(all, p("required"))
				}
				continue
			}
			ok := ru.typ == "" || reads(v, ru.typ) || (ru.typ == "number" && reads(v, "integer"))
			if !ok {
				all = append(all, p("type"))
			} else {
				cmpTo := func(b string) int {
					if ru.typ == "date" {
						return strings.Compare(v, b)
					}
					return rat(v).Cmp(rat(b))
				}
				if ru.hasMinimum && cmpTo(ru.minimum) < 0 {
					all = append(all, p("minimum"))
				}
				if ru.hasMax && cmpTo(ru.maximum) > 0 {
					all = append(all, p("maximum"))
				}
				n := utf8.RuneCountInString(v)
				if ru.minLength >= 0 && n < ru.minLength {
					all = append(all, p("min_length"))
				}
				if ru.maxLen >= 0 && n > ru.maxLen {
					all = append(all, p("max_length"))
				}
				if ru.hasPattern && !regexp.MustCompile(`^(?:`+ru.pattern+`)$`).MatchString(v) {
					all = append(all, p("pattern"))
				}
				if ru.enum != nil && !slices.Contains(ru.enum, v) {
					all = append(all, p("enum"))
				}
			}
			if ru.unique {
				key := v
				if ok && (ru.typ == "integer" || ru.typ == "number") {
					key = rat(v).RatString()
				}
				if f, seen := firstSeen[k][key]; seen {
					x := p("unique")
					x["first_row"] = f
					all = append(all, x)
				} else {
					firstSeen[k][key] = ri
				}
			}
		}
		cellsOf := func(names []string) ([]string, bool) {
			var out []string
			for _, n := range names {
				v := at(row, col(n))
				if isNull(v, q.nulls) {
					return nil, false
				}
				out = append(out, v)
			}
			return out, true
		}
		for k, u := range q.uniqueKeys {
			cells, ok := cellsOf(u)
			if !ok {
				continue
			}
			key := fmt.Sprintf("%q", cells)
			if f, seen := keySeen[k][key]; seen {
				all = append(all, m{"row": ri, "columns": u, "code": "unique_key", "first_row": f})
			} else {
				keySeen[k][key] = ri
			}
		}
		for _, ref := range q.references {
			cells, ok := cellsOf(ref.columns)
			if !ok {
				continue
			}
			if !slices.ContainsFunc(ref.values, func(v []string) bool { return slices.Equal(v, cells) }) {
				all = append(all, m{"row": ri, "columns": ref.columns, "code": "reference"})
			}
		}
	}
	list := []any{}
	for _, p := range all[:min(len(all), q.maxProblems)] {
		list = append(list, p)
	}
	return m{"valid": len(all) == 0, "problem_count": len(all), "problems": list}
}
