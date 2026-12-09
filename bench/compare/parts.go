package compare

import (
	"fmt"
	"slices"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/dataprep/bench/adapt/golars"
	"github.com/ZhijieGears/dataprep/bench/adapt/miller"
	"github.com/ZhijieGears/dataprep/bench/adapt/own"
	"github.com/ZhijieGears/dataprep/bench/adapt/sqlite"
	"github.com/ZhijieGears/dataprep/bench/cases"
	"github.com/ZhijieGears/dataprep/internal/casejson"
)

const Own = "自己写"

type Candidate struct {
	Name      string
	Footprint string
	Prepare   func(c map[string]any) any
	Run       func(in any) any
}

func (c Candidate) Input(k map[string]any) any {
	if c.Prepare == nil {
		return k
	}
	return c.Prepare(k)
}

type Part struct {
	Name       string
	Input      []string
	Candidates []Candidate
	Check      func(got any, k map[string]any) bool
}

var requestInput = []string{"request"}

var Parts = []Part{
	{Name: "表头定位与类型推断", Input: requestInput, Candidates: []Candidate{{Name: Own, Footprint: "own-layout", Prepare: own.PrepareLayout, Run: own.Layout}}},
	{Name: "数据质量剖析", Input: requestInput, Candidates: []Candidate{{Name: Own, Footprint: "own-profile", Prepare: own.PrepareProfile, Run: own.Profile}}},
	{Name: "逐行校验", Input: requestInput, Candidates: []Candidate{{Name: Own, Footprint: "own-validate", Prepare: own.PrepareValidate, Run: own.Validate}}},
	{Name: "字段与码值映射", Input: requestInput, Candidates: []Candidate{
		{Name: Own, Footprint: "own-map", Prepare: own.PrepareMap, Run: own.Map},
		{Name: "go-sqlite3", Footprint: "sqlite-map", Prepare: sqlite.PrepareMap, Run: sqlite.Map},
	}},
	{Name: "空白、大小写与 Unicode 规范化", Input: requestInput, Candidates: []Candidate{{Name: Own, Footprint: "own-local", Prepare: own.PrepareNormalize, Run: own.Normalize}}},
	{Name: "单位与日期（调 D1）", Input: requestInput, Candidates: []Candidate{{Name: Own, Footprint: "own-d1", Prepare: own.PrepareNormalize, Run: own.Normalize}}},
	{Name: "透视", Input: requestInput, Candidates: []Candidate{{Name: Own, Footprint: "own-pivot", Prepare: own.PreparePivot, Run: own.Pivot}}},
	{Name: "逆透视", Input: requestInput, Candidates: []Candidate{
		{Name: Own, Footprint: "own-unpivot", Prepare: own.PrepareUnpivot, Run: own.Unpivot},
		{Name: "Miller", Footprint: "miller-unpivot", Prepare: miller.PrepareUnpivot, Run: miller.Unpivot},
		{Name: "go-sqlite3", Footprint: "sqlite-unpivot", Prepare: sqlite.PrepareUnpivot, Run: sqlite.Unpivot},
	}},
	{Name: "拆分", Input: requestInput, Candidates: []Candidate{
		{Name: Own, Footprint: "own-split", Prepare: own.PrepareSplit, Run: own.Split},
		{Name: "go-sqlite3", Footprint: "sqlite-split", Prepare: sqlite.PrepareSplit, Run: sqlite.Split},
		{Name: "golars", Footprint: "golars-split", Prepare: golars.PrepareSplit, Run: golars.Split},
	}},
	{Name: "追加合并", Input: requestInput, Candidates: []Candidate{
		{Name: Own, Footprint: "own-append", Prepare: own.PrepareMerge, Run: own.Merge},
		{Name: "Miller", Footprint: "miller-append", Prepare: miller.PrepareMerge, Run: miller.Append},
		{Name: "go-sqlite3", Footprint: "sqlite-append", Prepare: sqlite.PrepareMerge, Run: sqlite.Append},
		{Name: "golars", Footprint: "golars-append", Prepare: golars.PrepareMerge, Run: golars.Append},
	}},
	{Name: "按键合并", Input: requestInput, Candidates: []Candidate{
		{Name: Own, Footprint: "own-join", Prepare: own.PrepareMerge, Run: own.Merge},
		{Name: "go-sqlite3", Footprint: "sqlite-join", Prepare: sqlite.PrepareMerge, Run: sqlite.Join},
	}},
}

func Find(names []string) ([]Part, error) {
	if len(names) == 0 {
		return Parts, nil
	}
	var out []Part
	for _, n := range names {
		i := slices.IndexFunc(Parts, func(p Part) bool { return p.Name == n })
		if i < 0 {
			return nil, fmt.Errorf("no part named %q", n)
		}
		out = append(out, Parts[i])
	}
	return out, nil
}

func (p Part) Cases(root string) ([]map[string]any, []string, error) {
	src, err := cases.Of(p.Name)
	if err != nil {
		return nil, nil, err
	}
	return src.Read(p.Name, root)
}

func (p Part) BenchCandidates(cs []map[string]any) []bench.Candidate {
	var out []bench.Candidate
	for i, c := range p.Candidates {
		if c.Footprint == "" {
			continue
		}
		b := bench.Candidate{Index: i, Calls: make([]func(), len(cs))}
		for j, k := range cs {
			in := c.Input(k)
			b.Calls[j] = func() { c.Run(in) }
		}
		out = append(out, b)
	}
	return out
}

func (p Part) Passes(c Candidate, in any, k map[string]any, echo []string) (pass bool) {
	defer func() {
		if recover() != nil {
			pass = false
		}
	}()
	if p.Check != nil {
		return p.Check(c.Run(in), k)
	}
	return casejson.Matches(c.Run(in), k, p.Input, echo)
}
