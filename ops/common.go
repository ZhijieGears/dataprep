// Package ops holds the operations of contract/openapi.yaml on the generated types; gear.go only dispatches.
package ops

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/ZhijieGears/dataprep/gen"
)

// RequestError is a request that cannot be processed: contract/openapi.yaml's dataprep.* codes, answered 400.
type RequestError struct {
	Code   string
	Detail string
}

func (e *RequestError) Error() string { return e.Detail }

const (
	CodeUnknownColumn   = "dataprep.unknown_column"
	CodeDuplicateColumn = "dataprep.duplicate_column"
	CodeExtraCells      = "dataprep.extra_cells"
	CodeInvalidRule     = "dataprep.invalid_rule"
	CodeColumnConflict  = "dataprep.column_conflict"
)

func requestErr(code, format string, a ...any) error {
	return &RequestError{Code: code, Detail: fmt.Sprintf(format, a...)}
}

// The values of the x-extensible-enum ProblemCode in contract/openapi.yaml; ops/contract_test.go keeps them equal.
const (
	ProblemMissingCells gen.ProblemCode = "missing_cells"
	ProblemExtraCells   gen.ProblemCode = "extra_cells"
	ProblemType         gen.ProblemCode = "type"
	ProblemRequired     gen.ProblemCode = "required"
	ProblemMinimum      gen.ProblemCode = "minimum"
	ProblemMaximum      gen.ProblemCode = "maximum"
	ProblemMinLength    gen.ProblemCode = "min_length"
	ProblemMaxLength    gen.ProblemCode = "max_length"
	ProblemPattern      gen.ProblemCode = "pattern"
	ProblemEnum         gen.ProblemCode = "enum"
	ProblemUnique       gen.ProblemCode = "unique"
	ProblemUniqueKey    gen.ProblemCode = "unique_key"
	ProblemReference    gen.ProblemCode = "reference"
	ProblemUnmapped     gen.ProblemCode = "unmapped"
	ProblemNotANumber   gen.ProblemCode = "not_a_number"
	ProblemUnit         gen.ProblemCode = "unit"
	ProblemDate         gen.ProblemCode = "date"
	ProblemDuplicate    gen.ProblemCode = "duplicate"
	ProblemEmptyKey     gen.ProblemCode = "empty_key"
)

var ProblemCodes = []gen.ProblemCode{
	ProblemMissingCells, ProblemExtraCells, ProblemType, ProblemRequired, ProblemMinimum, ProblemMaximum,
	ProblemMinLength, ProblemMaxLength, ProblemPattern, ProblemEnum, ProblemUnique, ProblemUniqueKey,
	ProblemReference, ProblemUnmapped, ProblemNotANumber, ProblemUnit, ProblemDate, ProblemDuplicate,
	ProblemEmptyKey,
}

// nullSet tells null cells (contract/openapi.yaml Nulls: default only the empty text).
type nullSet struct {
	only  bool
	texts map[string]struct{}
}

func newNulls(n []string) nullSet {
	if n == nil {
		return nullSet{only: true}
	}
	s := nullSet{texts: make(map[string]struct{}, len(n))}
	for _, t := range n {
		s.texts[t] = struct{}{}
	}
	return s
}

func (s nullSet) is(c string) bool {
	if s.only {
		return c == ""
	}
	_, ok := s.texts[c]
	return ok
}

// cell reads a missing cell of a short row as empty (contract/openapi.yaml).
func cell(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

type table struct {
	columns []string
	rows    [][]string
	index   map[string]int
}

// newTable refuses what contract/openapi.yaml refuses: columns not distinct, and rows longer than the columns
// unless ragged.
func newTable(t gen.Table, ragged bool) (*table, error) {
	tb := &table{columns: t.Columns, rows: t.Rows, index: make(map[string]int, len(t.Columns))}
	for i, c := range t.Columns {
		if _, ok := tb.index[c]; ok {
			return nil, requestErr(CodeDuplicateColumn, "column %q appears twice", c)
		}
		tb.index[c] = i
	}
	if !ragged {
		for r, row := range t.Rows {
			if len(row) > len(t.Columns) {
				return nil, requestErr(CodeExtraCells, "row %d has %d cells for %d columns", r, len(row), len(t.Columns))
			}
		}
	}
	return tb, nil
}

func (t *table) col(name string) (int, error) {
	i, ok := t.index[name]
	if !ok {
		return 0, requestErr(CodeUnknownColumn, "the table has no column %q", name)
	}
	return i, nil
}

func (t *table) cols(names []string) ([]int, error) {
	out := make([]int, len(names))
	for k, n := range names {
		i, err := t.col(n)
		if err != nil {
			return nil, err
		}
		out[k] = i
	}
	return out, nil
}

func isBlank(s string) bool {
	return strings.TrimFunc(s, unicode.IsSpace) == ""
}

func keyOf(row []string, idx []int, buf []byte) []byte {
	buf = buf[:0]
	for _, i := range idx {
		c := cell(row, i)
		buf = strconv.AppendInt(buf, int64(len(c)), 10)
		buf = append(buf, ':')
		buf = append(buf, c...)
	}
	return buf
}
