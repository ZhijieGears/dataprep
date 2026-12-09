package ops

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/ZhijieGears/dataprep/gen"
)

func nonBlank(row []string) int {
	n := 0
	for _, c := range row {
		if !isBlank(c) {
			n++
		}
	}
	return n
}

func width(row []string) int {
	for i := len(row) - 1; i >= 0; i-- {
		if !isBlank(row[i]) {
			return i + 1
		}
	}
	return 0
}

func half(w int) int { return (w + 1) / 2 }

// DetectLayout is detectLayout of contract/openapi.yaml.
func DetectLayout(req *gen.LayoutRequest) *gen.Layout {
	rows := req.Rows
	nulls := newNulls(req.Nulls)
	scan := min(req.ScanRows.Or(50), len(rows))
	w := 0
	for _, r := range rows[:scan] {
		w = max(w, nonBlank(r))
	}
	candidate := func(r []string) bool { return w > 0 && nonBlank(r) >= half(w) }
	h := -1
	for i, r := range rows[:scan] {
		if candidate(r) {
			h = i
			break
		}
	}
	for h >= 0 && h+1 < scan && candidate(rows[h+1]) && textOnly(rows[h+1]) && upperLevel(rows[h], rows[h+1]) {
		h++
	}
	out := &gen.Layout{HeaderRows: []int{}, BlankRows: []int{}, TotalRows: []int{}, Columns: []gen.LayoutColumn{}}
	header := h >= 0 && !votesData(rows, h, scan, nulls)
	switch {
	case h < 0:
		out.DataStart = 0
	case header:
		top := h
		for top > 0 && upperLevel(rows[top-1], rows[h]) {
			top--
		}
		for i := top; i <= h; i++ {
			out.HeaderRows = append(out.HeaderRows, i)
		}
		out.DataStart = h + 1
	default:
		out.DataStart = h
	}
	out.DataEnd = dataEnd(rows, out.DataStart, w)
	data := make([]int, 0, out.DataEnd-out.DataStart)
	for i := out.DataStart; i < out.DataEnd; i++ {
		if nonBlank(rows[i]) == 0 {
			out.BlankRows = append(out.BlankRows, i)
		} else {
			data = append(data, i)
		}
	}
	out.TotalRows = totals(rows, data, out.DataEnd)
	if len(out.TotalRows) > 0 {
		kept := data[:0]
		t := 0
		for _, r := range data {
			if t < len(out.TotalRows) && out.TotalRows[t] == r {
				t++
				continue
			}
			kept = append(kept, r)
		}
		data = kept
	}
	ncols := 0
	for _, r := range out.HeaderRows {
		ncols = max(ncols, width(rows[r]))
	}
	for _, r := range data {
		ncols = max(ncols, width(rows[r]))
	}
	names := headerNames(rows, out.HeaderRows, ncols, req.Join.Or(" "))
	threshold := req.Threshold.Or(1)
	for c := range ncols {
		var counts typeCounts
		nullCount := 0
		for _, r := range data {
			v := cell(rows[r], c)
			if nulls.is(v) {
				nullCount++
				continue
			}
			counts.add(classify(v))
		}
		t, k := counts.infer(threshold)
		col := gen.LayoutColumn{Index: c, Name: names[c], Type: t, Nulls: nullCount}
		if t != TypeString && t != TypeEmpty {
			for _, r := range data {
				v := cell(rows[r], c)
				if !nulls.is(v) && classify(v)&k == 0 {
					col.Mismatches++
					if len(col.MismatchRows) < 10 {
						col.MismatchRows = append(col.MismatchRows, r)
					}
				}
			}
		}
		out.Columns = append(out.Columns, col)
	}
	return out
}

func textOnly(row []string) bool {
	for _, v := range row {
		if !isBlank(v) && classify(v) != 0 {
			return false
		}
	}
	return true
}

func votesData(rows [][]string, h, scan int, nulls nullSet) bool {
	data, header := 0, 0
	for c, v := range rows[h] {
		if isBlank(v) {
			continue
		}
		var counts typeCounts
		for _, r := range rows[h+1 : scan] {
			if nonBlank(r) == 0 {
				continue
			}
			if x := cell(r, c); !nulls.is(x) {
				counts.add(classify(x))
			}
		}
		t, k := counts.infer(1)
		if t == TypeString || t == TypeEmpty {
			continue
		}
		if classify(v)&k != 0 {
			data++
		} else {
			header++
		}
	}
	return data > 0 && header == 0
}

func upperLevel(u, h []string) bool {
	if nonBlank(u) < 2 {
		return false
	}
	hw := width(h)
	if width(u) > hw {
		return false
	}
	spans := false
	for j, v := range u {
		if isBlank(v) {
			continue
		}
		if classify(v) != 0 {
			return false
		}
		if j+1 < hw && isBlank(cell(u, j+1)) && !isBlank(h[j+1]) {
			spans = true
		}
	}
	return spans
}

func dataEnd(rows [][]string, start, w int) int {
	last := -1
	for i := len(rows) - 1; i >= start; i-- {
		if nonBlank(rows[i]) > 0 {
			last = i
			break
		}
	}
	if last < 0 {
		return start
	}
	lastBlank := -1
	for i := last - 1; i >= start; i-- {
		if nonBlank(rows[i]) == 0 {
			lastBlank = i
			break
		}
	}
	if lastBlank >= 0 {
		notes := true
		for i := lastBlank + 1; i <= last; i++ {
			if n := nonBlank(rows[i]); n > 0 && n >= half(w) {
				notes = false
				break
			}
		}
		if notes {
			for last = lastBlank - 1; last >= start && nonBlank(rows[last]) == 0; last-- {
			}
		}
	}
	return last + 1
}

// totals finds the total rows among the data rows (contract/openapi.yaml detectLayout).
func totals(rows [][]string, data []int, end int) []int {
	out := []int{}
	from := 0
	for k, t := range data {
		last := t == end-1 || (t+1 < end && nonBlank(rows[t+1]) == 0)
		if !last || k-from < 2 {
			continue
		}
		numbers := 0
		ok := true
		for c, v := range rows[t] {
			if classify(v)&kNumber == 0 {
				continue
			}
			numbers++
			var s summer
			for _, r := range data[from:k] {
				if x := cell(rows[r], c); classify(x)&kNumber != 0 {
					s.add(parseDec(x))
				}
			}
			if cmpDec(decOf(s.result()), parseDec(v)) != 0 {
				ok = false
				break
			}
		}
		if ok && numbers > 0 {
			out = append(out, t)
			from = k + 1
		}
	}
	return out
}

func headerNames(rows [][]string, header []int, ncols int, join string) []string {
	names := make([]string, ncols)
	if len(header) > 0 {
		levels := header[:len(header)-1]
		filled := make([][]string, len(levels))
		for l, r := range levels {
			filled[l] = make([]string, ncols)
			label := ""
			for c := range ncols {
				if v := strings.TrimFunc(cell(rows[r], c), unicode.IsSpace); v != "" {
					label = v
				}
				filled[l][c] = label
			}
		}
		lowest := rows[header[len(header)-1]]
		for c := range ncols {
			var parts []string
			for l := range levels {
				if filled[l][c] != "" {
					parts = append(parts, filled[l][c])
				}
			}
			if v := strings.TrimFunc(cell(lowest, c), unicode.IsSpace); v != "" {
				parts = append(parts, v)
			}
			names[c] = strings.Join(parts, join)
		}
	}
	used := make(map[string]struct{}, ncols)
	for c, n := range names {
		if n == "" {
			n = "column_" + strconv.Itoa(c+1)
		}
		if _, ok := used[n]; ok {
			for k := 2; ; k++ {
				m := n + "_" + strconv.Itoa(k)
				if _, ok := used[m]; !ok {
					n = m
					break
				}
			}
		}
		used[n] = struct{}{}
		names[c] = n
	}
	return names
}
