package ops

import "github.com/ZhijieGears/dataprep/gen"

// The values of the x-extensible-enum ColumnType in contract/openapi.yaml; ops/contract_test.go keeps them equal.
const (
	TypeEmpty    gen.ColumnType = "empty"
	TypeBoolean  gen.ColumnType = "boolean"
	TypeInteger  gen.ColumnType = "integer"
	TypeNumber   gen.ColumnType = "number"
	TypeDate     gen.ColumnType = "date"
	TypeDatetime gen.ColumnType = "datetime"
	TypeTime     gen.ColumnType = "time"
	TypeString   gen.ColumnType = "string"
)

var ColumnTypes = []gen.ColumnType{TypeEmpty, TypeBoolean, TypeInteger, TypeNumber, TypeDate, TypeDatetime, TypeTime, TypeString}

type kinds uint8

const (
	kBoolean kinds = 1 << iota
	kInteger
	kNumber
	kDate
	kDatetime
	kTime
)

// inferOrder is the order contract/openapi.yaml (detectLayout) tries the types in.
var inferOrder = []struct {
	t gen.ColumnType
	k kinds
}{{TypeBoolean, kBoolean}, {TypeInteger, kInteger}, {TypeNumber, kNumber}, {TypeDate, kDate}, {TypeDatetime, kDatetime}, {TypeTime, kTime}}

func kindOf(t gen.ColumnType) kinds {
	for _, o := range inferOrder {
		if o.t == t {
			return o.k
		}
	}
	return 0
}

// classify gives the types a cell reads as, in the lexical forms of contract/openapi.yaml (Frictionless Table
// Schema v1 without locale variants).
func classify(s string) kinds {
	if s == "" {
		return 0
	}
	switch s {
	case "true", "True", "TRUE", "false", "False", "FALSE":
		return kBoolean
	}
	switch c := s[0]; {
	case c >= '0' && c <= '9', c == '+', c == '-', c == '.':
		if k := numberKind(s); k != 0 {
			return k
		}
		if c >= '0' && c <= '9' {
			return temporalKind(s)
		}
	}
	return 0
}

func digits(s string, i int) int {
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	return j - i
}

func numberKind(s string) kinds {
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i++
	}
	intDigits := digits(s, i)
	i += intDigits
	if i == len(s) {
		if intDigits == 0 {
			return 0
		}
		return kInteger | kNumber
	}
	fracDigits := 0
	if s[i] == '.' {
		i++
		fracDigits = digits(s, i)
		i += fracDigits
	}
	if intDigits+fracDigits == 0 {
		return 0
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		n := digits(s, i)
		if n == 0 || n > 4 {
			return 0
		}
		i += n
	}
	if i != len(s) {
		return 0
	}
	return kNumber
}

func num2(s string, i int) (int, bool) {
	if i+2 > len(s) || s[i] < '0' || s[i] > '9' || s[i+1] < '0' || s[i+1] > '9' {
		return 0, false
	}
	return int(s[i]-'0')*10 + int(s[i+1]-'0'), true
}

func isDate(s string) bool {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	hi, ok1 := num2(s, 0)
	lo, ok2 := num2(s, 2)
	m, ok3 := num2(s, 5)
	d, ok4 := num2(s, 8)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return false
	}
	y := hi*100 + lo
	if y < 1 || m < 1 || m > 12 || d < 1 {
		return false
	}
	return d <= daysIn(y, m)
}

func daysIn(y, m int) int {
	switch m {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

func isTime(s string) bool {
	if len(s) < 8 || s[2] != ':' || s[5] != ':' {
		return false
	}
	h, ok1 := num2(s, 0)
	m, ok2 := num2(s, 3)
	sec, ok3 := num2(s, 6)
	if !ok1 || !ok2 || !ok3 || h > 23 || m > 59 || sec > 59 {
		return false
	}
	i := 8
	if i < len(s) && s[i] == '.' {
		n := digits(s, i+1)
		if n == 0 {
			return false
		}
		i += 1 + n
	}
	switch {
	case i == len(s):
		return true
	case s[i] == 'Z':
		return i+1 == len(s)
	case s[i] == '+' || s[i] == '-':
		oh, ok1 := num2(s, i+1)
		om, ok2 := num2(s, i+4)
		return len(s) == i+6 && s[i+3] == ':' && ok1 && ok2 && oh <= 23 && om <= 59
	}
	return false
}

func temporalKind(s string) kinds {
	if len(s) == 10 {
		if isDate(s) {
			return kDate
		}
		return 0
	}
	if len(s) > 10 && (s[10] == 'T' || s[10] == ' ') && isDate(s[:10]) && isTime(s[11:]) {
		return kDatetime
	}
	if isTime(s) {
		return kTime
	}
	return 0
}

func isTrue(s string) bool { return s == "true" || s == "True" || s == "TRUE" }

type typeCounts struct {
	nonNull int
	by      [6]int
}

func (c *typeCounts) add(k kinds) {
	c.nonNull++
	for i := range c.by {
		if k&(1<<i) != 0 {
			c.by[i]++
		}
	}
}

// infer picks the type at the threshold (contract/openapi.yaml detectLayout).
func (c *typeCounts) infer(threshold float64) (gen.ColumnType, kinds) {
	if c.nonNull == 0 {
		return TypeEmpty, 0
	}
	for i, o := range inferOrder {
		if float64(c.by[i]) >= threshold*float64(c.nonNull) {
			return o.t, o.k
		}
	}
	return TypeString, 0
}

// IsNumber tells a cell of contract/openapi.yaml's number form.
func IsNumber(s string) bool { return classify(s)&kNumber != 0 }
