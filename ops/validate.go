package ops

import (
	"regexp"
	"unicode/utf8"

	"github.com/ZhijieGears/dataprep/gen"
)

type condition struct {
	col   int
	is    gen.ConditionIs
	value string
}

type rule struct {
	col      int
	name     string
	when     []condition
	kind     kinds
	typed    bool
	min, max *bound
	pattern  *regexp.Regexp
	enum     map[string]struct{}
	required bool
	seen     map[string]int
	minLen   int
	maxLen   int
}

type bound struct {
	d    dec
	text string
}

func (b *bound) cmp(v string, k kinds) int {
	if k == kDate {
		switch {
		case v < b.text:
			return -1
		case v > b.text:
			return 1
		}
		return 0
	}
	return cmpDec(parseDec(v), b.d)
}

func parseBound(s string, k kinds) (*bound, bool) {
	c := classify(s)
	switch {
	case k == kDate && c&kDate != 0:
		return &bound{text: s}, true
	case (k == kInteger || k == kNumber) && c&kNumber != 0:
		return &bound{d: parseDec(s)}, true
	}
	return nil, false
}

func compileRule(t *table, i int, r gen.Rule) (*rule, error) {
	col, err := t.col(r.Column)
	if err != nil {
		return nil, err
	}
	out := &rule{col: col, name: r.Column, required: r.Required.Or(false), minLen: -1, maxLen: -1}
	for _, w := range r.When {
		c, err := t.col(w.Column)
		if err != nil {
			return nil, err
		}
		if w.Is == gen.ConditionIsEquals && !w.Value.Set {
			return nil, requestErr(CodeInvalidRule, "rule %d: a condition equals without a value", i)
		}
		out.when = append(out.when, condition{c, w.Is, w.Value.Or("")})
	}
	if ty, ok := r.Type.Get(); ok && ty != gen.RuleTypeString {
		out.kind = kindOf(gen.ColumnType(ty))
		out.typed = true
	}
	for _, b := range []struct {
		v   gen.OptString
		dst **bound
	}{{r.Minimum, &out.min}, {r.Maximum, &out.max}} {
		s, ok := b.v.Get()
		if !ok {
			continue
		}
		if out.kind != kInteger && out.kind != kNumber && out.kind != kDate {
			return nil, requestErr(CodeInvalidRule, "rule %d: minimum and maximum need type integer, number or date", i)
		}
		bd, ok := parseBound(s, out.kind)
		if !ok {
			return nil, requestErr(CodeInvalidRule, "rule %d: %q is not a value of type %s", i, s, r.Type.Value)
		}
		*b.dst = bd
	}
	if p, ok := r.Pattern.Get(); ok {
		re, err := regexp.Compile(`^(?:` + p + `)$`)
		if err != nil {
			return nil, requestErr(CodeInvalidRule, "rule %d: pattern: %v", i, err)
		}
		out.pattern = re
	}
	if r.Enum != nil {
		out.enum = make(map[string]struct{}, len(r.Enum))
		for _, e := range r.Enum {
			out.enum[e] = struct{}{}
		}
	}
	if r.Unique.Or(false) {
		out.seen = map[string]int{}
	}
	out.minLen, out.maxLen = r.MinLength.Or(-1), r.MaxLength.Or(-1)
	return out, nil
}

func (r *rule) applies(row []string, nulls nullSet) bool {
	for _, c := range r.when {
		v := cell(row, c.col)
		switch c.is {
		case gen.ConditionIsPresent:
			if nulls.is(v) {
				return false
			}
		case gen.ConditionIsTrue:
			if !isTrue(v) {
				return false
			}
		case gen.ConditionIsEquals:
			if v != c.value {
				return false
			}
		}
	}
	return true
}

type key struct {
	cols  []int
	names []string
	seen  map[string]int
	allow map[string]struct{}
}

type problems struct {
	max   int
	count int
	list  []gen.RowProblem
}

func (p *problems) add(x gen.RowProblem) {
	p.count++
	if len(p.list) < p.max {
		p.list = append(p.list, x)
	}
}

// ValidateRows is validateRows of contract/openapi.yaml.
func ValidateRows(req *gen.ValidateRequest) (*gen.Validation, error) {
	t, err := newTable(req.Table, true)
	if err != nil {
		return nil, err
	}
	nulls := newNulls(req.Nulls)
	rules := make([]*rule, len(req.Rules))
	for i, r := range req.Rules {
		if rules[i], err = compileRule(t, i, r); err != nil {
			return nil, err
		}
	}
	var keys []*key
	for _, u := range req.UniqueKeys {
		cols, err := t.cols(u)
		if err != nil {
			return nil, err
		}
		keys = append(keys, &key{cols: cols, names: u, seen: map[string]int{}})
	}
	for i, ref := range req.References {
		cols, err := t.cols(ref.Columns)
		if err != nil {
			return nil, err
		}
		k := &key{cols: cols, names: ref.Columns, allow: make(map[string]struct{}, len(ref.Values))}
		all := make([]int, len(cols))
		for j := range all {
			all[j] = j
		}
		var buf []byte
		for _, v := range ref.Values {
			if len(v) != len(cols) {
				return nil, requestErr(CodeInvalidRule, "reference %d: a value has %d cells for %d columns", i, len(v), len(cols))
			}
			buf = keyOf(v, all, buf)
			k.allow[string(buf)] = struct{}{}
		}
		keys = append(keys, k)
	}
	p := &problems{max: req.MaxProblems.Or(1000), list: []gen.RowProblem{}}
	var buf []byte
	ncols := len(t.columns)
	for r, row := range t.rows {
		switch {
		case len(row) < ncols:
			p.add(gen.RowProblem{Row: r, Code: ProblemMissingCells})
		case len(row) > ncols:
			p.add(gen.RowProblem{Row: r, Code: ProblemExtraCells})
		}
		for i, ru := range rules {
			if ru.applies(row, nulls) {
				ru.check(r, i, cell(row, ru.col), nulls, p)
			}
		}
		for _, k := range keys {
			complete := true
			for _, c := range k.cols {
				if nulls.is(cell(row, c)) {
					complete = false
					break
				}
			}
			if !complete {
				continue
			}
			buf = keyOf(row, k.cols, buf)
			if k.allow != nil {
				if _, ok := k.allow[string(buf)]; !ok {
					p.add(gen.RowProblem{Row: r, Columns: k.names, Code: ProblemReference})
				}
				continue
			}
			if first, ok := k.seen[string(buf)]; ok {
				p.add(gen.RowProblem{Row: r, Columns: k.names, Code: ProblemUniqueKey, FirstRow: gen.NewOptInt(first)})
			} else {
				k.seen[string(buf)] = r
			}
		}
	}
	return &gen.Validation{Valid: p.count == 0, ProblemCount: p.count, Problems: p.list}, nil
}

func (r *rule) check(row, i int, v string, nulls nullSet, p *problems) {
	at := func(code gen.ProblemCode) gen.RowProblem {
		return gen.RowProblem{Row: row, Column: gen.NewOptString(r.name), Code: code, Value: gen.NewOptString(v), Rule: gen.NewOptInt(i)}
	}
	if nulls.is(v) {
		if r.required {
			p.add(at(ProblemRequired))
		}
		return
	}
	c := classify(v)
	typeOK := !r.typed || c&r.kind != 0
	if !typeOK {
		p.add(at(ProblemType))
	} else {
		if r.min != nil && r.min.cmp(v, r.kind) < 0 {
			p.add(at(ProblemMinimum))
		}
		if r.max != nil && r.max.cmp(v, r.kind) > 0 {
			p.add(at(ProblemMaximum))
		}
		if r.minLen >= 0 || r.maxLen >= 0 {
			n := utf8.RuneCountInString(v)
			if r.minLen >= 0 && n < r.minLen {
				p.add(at(ProblemMinLength))
			}
			if r.maxLen >= 0 && n > r.maxLen {
				p.add(at(ProblemMaxLength))
			}
		}
		if r.pattern != nil && !r.pattern.MatchString(v) {
			p.add(at(ProblemPattern))
		}
		if r.enum != nil {
			if _, ok := r.enum[v]; !ok {
				p.add(at(ProblemEnum))
			}
		}
	}
	if r.seen != nil {
		k := v
		if typeOK && (r.kind == kInteger || r.kind == kNumber) {
			k = parseDec(v).canonical()
		}
		if first, ok := r.seen[k]; ok {
			x := at(ProblemUnique)
			x.FirstRow = gen.NewOptInt(first)
			p.add(x)
		} else {
			r.seen[k] = row
		}
	}
}
