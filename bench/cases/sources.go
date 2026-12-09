package cases

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// largeRows is the size of the generated large table of each part: big enough that the per-row work, not the
// per-request overhead, decides the readings (launchpad docs/platform/gears.md section 2.3).
const largeRows = 20000

func init() {
	Sources["表头定位与类型推断"] = Source{File: "detectLayout.json", Generate: one(largeLayout)}
	Sources["数据质量剖析"] = Source{File: "profileColumns.json", Generate: one(largeProfile)}
	Sources["逐行校验"] = Source{File: "validateRows.json", Generate: one(largeValidate)}
	Sources["字段与码值映射"] = Source{File: "mapTable.json", Generate: one(largeMap)}
	Sources["空白、大小写与 Unicode 规范化"] = Source{File: "normalizeColumns.json", Select: steps(false), Generate: one(largeLocal)}
	Sources["单位与日期（调 D1）"] = Source{File: "normalizeColumns.json", Select: steps(true), Generate: one(largeUnits)}
	Sources["透视"] = Source{File: "pivotTable.json", Generate: one(largePivot)}
	Sources["逆透视"] = Source{File: "unpivotTable.json", Generate: one(largeUnpivot)}
	Sources["拆分"] = Source{File: "splitTable.json", Generate: one(largeSplit)}
	Sources["追加合并"] = Source{File: "mergeTables.json", Select: mode("append"), Generate: one(largeAppend)}
	Sources["按键合并"] = Source{File: "mergeTables.json", Select: mode("join"), Generate: one(largeJoin)}
}

type m = map[string]any

func one(f func() m) func() []map[string]any {
	return func() []map[string]any { return []map[string]any{f()} }
}

func request(c map[string]any) map[string]any {
	r, _ := c["request"].(map[string]any)
	return r
}

// steps selects the normalizeColumns cases whose steps call the D1 Gears (unit and date in contract/openapi.yaml)
// or those that do not.
func steps(remote bool) func(map[string]any) bool {
	return func(c map[string]any) bool {
		calls := false
		cols, _ := request(c)["columns"].([]any)
		for _, x := range cols {
			ss, _ := x.(map[string]any)["steps"].([]any)
			for _, s := range ss {
				if st, _ := s.(map[string]any); st["op"] == "unit" || st["op"] == "date" {
					calls = true
				}
			}
		}
		return calls == remote
	}
}

func mode(want string) func(map[string]any) bool {
	return func(c map[string]any) bool { return request(c)["mode"] == want }
}

func tbl(columns []string, rows [][]string) m {
	return m{"columns": anys(columns), "rows": grid(rows)}
}

func anys(s []string) []any {
	out := make([]any, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}

func grid(rows [][]string) []any {
	out := make([]any, len(rows))
	for i, r := range rows {
		out[i] = anys(r)
	}
	return out
}

func ints(xs []int) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func big5(i int) string { return strconv.Itoa(i) }

func largeLayout() m {
	rows := [][]string{{"Stock list"}, {}, {"id", "name", "qty", "price", "date"}}
	for i := 1; i <= largeRows; i++ {
		rows = append(rows, []string{big5(i), fmt.Sprintf("n%d", i%100), big5(i%7 + 1), fmt.Sprintf("%d.25", i%90), fmt.Sprintf("2024-%02d-%02d", i%12+1, i%28+1)})
	}
	col := func(i int, name, t string) m {
		return m{"index": i, "name": name, "type": t, "nulls": 0, "mismatches": 0}
	}
	return m{
		"note": "generated: a title, a blank row, a header and 20000 rows", "request": m{"rows": grid(rows)},
		"header_rows": ints([]int{2}), "data_start": 3, "data_end": largeRows + 3, "blank_rows": []any{}, "total_rows": []any{},
		"columns": []any{col(0, "id", "integer"), col(1, "name", "string"), col(2, "qty", "integer"), col(3, "price", "number"), col(4, "date", "date")},
	}
}

func largeProfile() m {
	rows := make([][]string, largeRows)
	for i := range rows {
		rows[i] = []string{big5(i + 1), fmt.Sprintf("g%d", (i+1)%10)}
	}
	n := largeRows
	// The quartiles of 1..n by Hyndman and Fan type 7 (1996): 1 + (n-1)p; the sample standard deviation is
	// sqrt(n(n+1)/12).
	q := func(p *big.Rat) string {
		x := new(big.Rat).Mul(big.NewRat(int64(n-1), 1), p)
		x.Add(x, big.NewRat(1, 1))
		return strings.TrimRight(strings.TrimRight(x.FloatString(2), "0"), ".")
	}
	q1, q3 := q(big.NewRat(1, 4)), q(big.NewRat(3, 4))
	iqr := new(big.Rat).Sub(rat(q3), rat(q1))
	fence := new(big.Rat).Mul(iqr, big.NewRat(3, 2))
	top := []any{}
	for _, g := range []int{1, 2, 3, 4, 5} {
		top = append(top, m{"value": fmt.Sprintf("g%d", g), "count": n / 10})
	}
	idTop := []any{}
	for i := 1; i <= 5; i++ {
		idTop = append(idTop, m{"value": big5(i), "count": 1})
	}
	return m{
		"note": "generated: 20000 rows, the integers 1 to n and ten groups", "request": m{"table": tbl([]string{"id", "group"}, rows)},
		"rows": n,
		"columns": []any{
			m{
				"name": "id", "type": "integer", "count": n, "nulls": 0, "distinct": n, "duplicates": 0, "top": idTop,
				"min_length": 1, "max_length": len(big5(n)),
				"numbers": m{
					"min": "1", "max": big5(n), "sum": big5(n * (n + 1) / 2), "mean": float64(n+1) / 2,
					// n(n+1)/12 is exact in an IEEE 754 double for n = 20000.
					"stddev": math.Sqrt(float64(n) * float64(n+1) / 12),
					"q1":     q1, "median": q(big.NewRat(1, 2)), "q3": q3,
					"lower_fence": plain(new(big.Rat).Sub(rat(q1), fence)), "upper_fence": plain(new(big.Rat).Add(rat(q3), fence)),
					"outliers": 0, "outlier_rows": []any{},
				},
			},
			m{"name": "group", "type": "string", "count": n, "nulls": 0, "distinct": 10, "duplicates": n - 10, "top": top, "min_length": 2, "max_length": 2},
		},
	}
}

func rat(s string) *big.Rat {
	x, _ := new(big.Rat).SetString(s)
	return x
}

// plain writes a terminating decimal as contract/openapi.yaml says: no exponent, no trailing zeros.
func plain(x *big.Rat) string {
	if x.IsInt() {
		return x.Num().String()
	}
	for k := 1; ; k++ {
		if s := x.FloatString(k); rat(s).Cmp(x) == 0 {
			return strings.TrimRight(s, "0")
		}
	}
}

func largeValidate() m {
	rows := make([][]string, largeRows)
	var problems []any
	for i := range rows {
		qty := big5(i%7 + 1)
		if i%1000 == 999 {
			qty = "0"
			problems = append(problems, m{"row": i, "column": "qty", "code": "minimum", "value": "0", "rule": 2})
		}
		rows[i] = []string{big5(i + 1), fmt.Sprintf("n%d", i), qty}
	}
	return m{
		"note": "generated: 20000 rows, every thousandth below the minimum",
		"request": m{"table": tbl([]string{"id", "name", "qty"}, rows), "rules": []any{
			m{"column": "id", "type": "integer", "unique": true, "required": true},
			m{"column": "name", "required": true, "pattern": "n[0-9]+"},
			m{"column": "qty", "type": "integer", "minimum": "1", "maximum": "7"},
		}},
		"valid": false, "problem_count": len(problems), "problems": problems,
	}
}

func largeMap() m {
	rows := make([][]string, largeRows)
	out := make([][]string, largeRows)
	codes := []string{"M", "F", "X"}
	names := map[string]string{"M": "male", "F": "female", "X": "other"}
	for i := range rows {
		c := codes[i%3]
		rows[i] = []string{big5(i), fmt.Sprintf("first%d", i), fmt.Sprintf("last%d", i), c}
		out[i] = []string{fmt.Sprintf("first%d last%d", i, i), names[c], big5(i), "src"}
	}
	return m{
		"note": "generated: 20000 rows joined, recoded, renamed and a constant",
		"request": m{"table": tbl([]string{"id", "first", "last", "sex"}, rows), "columns": []any{
			m{"name": "name", "join": m{"columns": anys([]string{"first", "last"})}},
			m{"name": "gender", "from": "sex", "codes": []any{m{"from": "M", "to": "male"}, m{"from": "F", "to": "female"}, m{"from": "X", "to": "other"}}},
			m{"name": "key", "from": "id"},
			m{"name": "source", "value": "src"},
		}},
		"table": tbl([]string{"name", "gender", "key", "source"}, out), "problems": []any{},
	}
}

func largeLocal() m {
	rows := make([][]string, largeRows)
	out := make([][]string, largeRows)
	for i := range rows {
		rows[i] = []string{fmt.Sprintf("  item  number %d ", i), fmt.Sprintf("ＣＯＤＥ%d", i%50)}
		out[i] = []string{fmt.Sprintf("ITEM NUMBER %d", i), fmt.Sprintf("code%d", i%50)}
	}
	return m{
		"note": "generated: 20000 rows, white space and case in one column, width and case in another",
		"request": m{"table": tbl([]string{"label", "code"}, rows), "columns": []any{
			m{"column": "label", "steps": []any{m{"op": "collapse_space"}, m{"op": "upper"}}},
			m{"column": "code", "steps": []any{m{"op": "nfkc"}, m{"op": "lower"}}},
		}},
		"table": tbl([]string{"label", "code"}, out), "problems": []any{},
	}
}

func largeUnits() m {
	rows := make([][]string, largeRows)
	out := make([][]string, largeRows)
	// A pound is 0.45359237 kilogram in CLDR 48 (https://github.com/unicode-org/cldr/blob/main/common/supplemental/units.xml).
	pound := rat("0.45359237")
	for i := range rows {
		v := big5(i % 2000)
		rows[i] = []string{v}
		out[i] = []string{plain(new(big.Rat).Mul(rat(v), pound))}
	}
	return m{
		"note": "generated: 20000 rows, 2000 distinct weights in pounds to kilograms",
		"request": m{"table": tbl([]string{"w"}, rows), "columns": []any{
			m{"column": "w", "steps": []any{m{"op": "unit", "unit": m{"from": "pound", "to": "kilogram"}}}},
		}},
		"table": tbl([]string{"w"}, out), "problems": []any{},
	}
}

func largePivot() m {
	const regions = largeRows / 12
	var rows, out [][]string
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	for r := range regions {
		o := []string{fmt.Sprintf("r%d", r)}
		for k, mo := range months {
			v := big5(r*12 + k)
			rows = append(rows, []string{fmt.Sprintf("r%d", r), mo, v})
			o = append(o, v)
		}
		out = append(out, o)
	}
	return m{
		"note":    "generated: 1666 regions by 12 months, long to wide",
		"request": m{"table": tbl([]string{"region", "month", "sales"}, rows), "index": anys([]string{"region"}), "key": "month", "value": "sales"},
		"table":   tbl(append([]string{"region"}, months...), out), "problems": []any{},
	}
}

func largeUnpivot() m {
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	var rows, out [][]string
	for i := range largeRows / 12 {
		row := []string{fmt.Sprintf("r%d", i)}
		for k, mo := range months {
			v := big5(i*12 + k)
			row = append(row, v)
			out = append(out, []string{fmt.Sprintf("r%d", i), mo, v})
		}
		rows = append(rows, row)
	}
	return m{
		"note":    "generated: 1666 rows by 12 months, wide to long",
		"request": m{"table": tbl(append([]string{"region"}, months...), rows), "id": anys([]string{"region"}), "key_name": "month", "value_name": "sales"},
		"table":   tbl([]string{"region", "month", "sales"}, out), "problems": []any{},
	}
}

func largeSplit() m {
	rows := make([][]string, largeRows)
	parts := make([][][]string, 10)
	for i := range rows {
		rows[i] = []string{big5(i), fmt.Sprintf("g%d", i%10)}
		parts[i%10] = append(parts[i%10], rows[i])
	}
	var ps []any
	for g, p := range parts {
		ps = append(ps, m{"key": anys([]string{fmt.Sprintf("g%d", g)}), "table": tbl([]string{"id", "group"}, p)})
	}
	return m{
		"note":    "generated: 20000 rows split by a key of ten values",
		"request": m{"table": tbl([]string{"id", "group"}, rows), "by": anys([]string{"group"})},
		"parts":   ps,
	}
}

func largeAppend() m {
	var tables []any
	var out [][]string
	for t := range 4 {
		var rows [][]string
		for i := range largeRows / 4 {
			id := big5(t*largeRows/4 + i)
			if t%2 == 0 {
				rows = append(rows, []string{id, "n" + id})
				out = append(out, []string{id, "n" + id, ""})
			} else {
				rows = append(rows, []string{"c" + id, id, "n" + id})
				out = append(out, []string{id, "n" + id, "c" + id})
			}
		}
		if t%2 == 0 {
			tables = append(tables, tbl([]string{"id", "name"}, rows))
		} else {
			tables = append(tables, tbl([]string{"city", "id", "name"}, rows))
		}
	}
	return m{
		"note":    "generated: four tables of 5000 rows, two shapes of columns",
		"request": m{"tables": tables, "mode": "append"},
		"table":   tbl([]string{"id", "name", "city"}, out), "problems": []any{},
	}
}

func largeJoin() m {
	var left, right, out [][]string
	for i := range largeRows {
		id := big5(i)
		left = append(left, []string{id, "n" + id})
		if i%2 == 0 {
			right = append(right, []string{"c" + id, id})
		}
	}
	for i := range largeRows {
		id := big5(i)
		city := ""
		if i%2 == 0 {
			city = "c" + id
		}
		out = append(out, []string{id, "n" + id, city})
	}
	return m{
		"note":    "generated: 20000 rows left-joined to 10000",
		"request": m{"tables": []any{tbl([]string{"id", "name"}, left), tbl([]string{"city", "id"}, right)}, "mode": "join", "keys": anys([]string{"id"}), "how": "left"},
		"table":   tbl([]string{"id", "name", "city"}, out), "problems": []any{},
	}
}
