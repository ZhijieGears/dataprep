// Package own calls this Gear in process. A Prepare function turns a case into the generated request once,
// outside the timing (devkit v0.16.2 README, bench/); the Run functions only call the operation.
package own

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/ZhijieGears/calendar"
	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/quantity"

	"github.com/ZhijieGears/dataprep"
	"github.com/ZhijieGears/dataprep/gen"
)

var gear = sync.OnceValue(func() *dataprep.Gear {
	root := filepath.Join(os.TempDir(), "dataprep-bench-data")
	// The units (quantity and calendar, gear.yaml needs) load on first use: a part that does not call them does not
	// carry them in its footprint; their own load is measured by gearbench -load (devkit v0.16.2 README).
	c := gearkit.LoadModes()["lazy"]
	c.Needs = map[string]gearkit.Needed{}
	for name, m := range map[string][]byte{"dataprep": dataprep.Manifest, "quantity": quantity.Manifest, "calendar": calendar.Manifest} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			panic(err)
		}
		if err := datapack.Install(dir, m); err != nil {
			panic(err)
		}
		if name != "dataprep" {
			c.Needs[name] = gearkit.Needed{Data: dir}
		}
	}
	g, _, err := dataprep.New(filepath.Join(root, "dataprep"), c)
	if err != nil {
		panic(err)
	}
	return g
})

type request interface{ UnmarshalJSON([]byte) error }

func prepare[R any, P interface {
	*R
	request
}](c map[string]any) any {
	b, err := json.Marshal(c["request"])
	if err != nil {
		panic(err)
	}
	p := P(new(R))
	if err := p.UnmarshalJSON(b); err != nil {
		panic(err)
	}
	gear()
	return p
}

var (
	PrepareLayout    = prepare[gen.LayoutRequest]
	PrepareProfile   = prepare[gen.ProfileRequest]
	PrepareValidate  = prepare[gen.ValidateRequest]
	PrepareMap       = prepare[gen.MapRequest]
	PrepareNormalize = prepare[gen.NormalizeRequest]
	PreparePivot     = prepare[gen.PivotRequest]
	PrepareUnpivot   = prepare[gen.UnpivotRequest]
	PrepareSplit     = prepare[gen.SplitRequest]
	PrepareMerge     = prepare[gen.MergeRequest]
)

func as[T any](v any) T {
	t, _ := v.(T)
	return t
}

var ctx = context.Background()

func result[T any](r T, err error) any {
	if err != nil {
		return err
	}
	return r
}

func Layout(in any) any   { return result(gear().DetectLayout(ctx, as[*gen.LayoutRequest](in))) }
func Profile(in any) any  { return result(gear().ProfileColumns(ctx, as[*gen.ProfileRequest](in))) }
func Validate(in any) any { return result(gear().ValidateRows(ctx, as[*gen.ValidateRequest](in))) }
func Map(in any) any      { return result(gear().MapTable(ctx, as[*gen.MapRequest](in))) }
func Normalize(in any) any {
	return result(gear().NormalizeColumns(ctx, as[*gen.NormalizeRequest](in)))
}
func Pivot(in any) any   { return result(gear().PivotTable(ctx, as[*gen.PivotRequest](in))) }
func Unpivot(in any) any { return result(gear().UnpivotTable(ctx, as[*gen.UnpivotRequest](in))) }
func Split(in any) any   { return result(gear().SplitTable(ctx, as[*gen.SplitRequest](in))) }
func Merge(in any) any   { return result(gear().MergeTables(ctx, as[*gen.MergeRequest](in))) }
