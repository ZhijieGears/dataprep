package dataprep

import (
	"context"
	_ "embed"
	"errors"
	"net/http"

	"github.com/ZhijieGears/calendar"
	calendargen "github.com/ZhijieGears/calendar/gen"
	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/quantity"
	quantitygen "github.com/ZhijieGears/quantity/gen"

	"github.com/ZhijieGears/dataprep/gen"
	"github.com/ZhijieGears/dataprep/ops"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct {
	quantity func() (*quantity.Gear, error)
	calendar func() (*calendar.Gear, error)
}

var _ gen.Handler = (*Gear)(nil)

// New builds the Gear. Its load units (launchpad gears/README.md section 2.5) are the two Gears of
// gear.yaml needs that normalizeColumns calls (launchpad gears/README.md section 2.2), each opened on its own
// directory and config, which c.Need gives; both at start-up unless the config makes them lazy.
func New(dataDir string, c gearkit.Config) (*Gear, *gearkit.Units, error) {
	units := gearkit.NewUnits(c)
	if _, err := units.Data(dataDir, Manifest); err != nil {
		return nil, nil, err
	}
	qDir, qConfig, err := c.Need("quantity")
	if err != nil {
		return nil, nil, err
	}
	cDir, cConfig, err := c.Need("calendar")
	if err != nil {
		return nil, nil, err
	}
	g := &Gear{
		quantity: gearkit.Unit(units, "quantity", func() (*quantity.Gear, error) {
			q, _, err := quantity.New(qDir, qConfig)
			return q, err
		}),
		calendar: gearkit.Unit(units, "calendar", func() (*calendar.Gear, error) {
			x, _, err := calendar.New(cDir, cConfig)
			return x, err
		}),
	}
	if err := units.Start(); err != nil {
		return nil, nil, err
	}
	return g, units, nil
}

func Open(dataDir string, c gearkit.Config) (http.Handler, error) {
	g, _, err := New(dataDir, c)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

func Handler(g *Gear) (http.Handler, error) {
	return gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
}

func (g *Gear) DetectLayout(_ context.Context, req *gen.LayoutRequest) (*gen.Layout, error) {
	return ops.DetectLayout(req), nil
}

func (g *Gear) ProfileColumns(_ context.Context, req *gen.ProfileRequest) (*gen.Profile, error) {
	return ops.ProfileColumns(req)
}

func (g *Gear) ValidateRows(_ context.Context, req *gen.ValidateRequest) (*gen.Validation, error) {
	return ops.ValidateRows(req)
}

func (g *Gear) MapTable(_ context.Context, req *gen.MapRequest) (*gen.TableResult, error) {
	return ops.MapTable(req)
}

func (g *Gear) NormalizeColumns(ctx context.Context, req *gen.NormalizeRequest) (*gen.TableResult, error) {
	return ops.NormalizeColumns(ctx, req, d1{g})
}

func (g *Gear) PivotTable(_ context.Context, req *gen.PivotRequest) (*gen.TableResult, error) {
	return ops.PivotTable(req)
}

func (g *Gear) UnpivotTable(_ context.Context, req *gen.UnpivotRequest) (*gen.TableResult, error) {
	return ops.UnpivotTable(req)
}

func (g *Gear) SplitTable(_ context.Context, req *gen.SplitRequest) (*gen.Split, error) {
	return ops.SplitTable(req)
}

func (g *Gear) MergeTables(_ context.Context, req *gen.MergeRequest) (*gen.TableResult, error) {
	return ops.MergeTables(req)
}

func (g *Gear) NewError(ctx context.Context, err error) *gen.ProblemStatusCode {
	var p gearkit.Problem
	if re, ok := errors.AsType[*ops.RequestError](err); ok {
		p = gearkit.Problem{Status: http.StatusBadRequest, Code: re.Code, Detail: re.Detail}
	} else {
		p = gearkit.ProblemFor(ctx, err)
	}
	return &gen.ProblemStatusCode{StatusCode: p.Status, Response: gen.Problem{
		Type: "about:blank", Status: p.Status, Code: p.Code, Retryable: p.Retryable,
		Detail: gen.NewOptString(p.Detail),
	}}
}

// d1 is ops.D1 on quantity and calendar, called in the process: the normalizeColumns of contract/openapi.yaml.
type d1 struct{ g *Gear }

func (d d1) Units(ctx context.Context, s gen.UnitStep, values []string) ([]ops.Converted, error) {
	q, err := d.g.quantity()
	if err != nil {
		return nil, err
	}
	places := quantitygen.OptInt{Value: s.Places.Value, Set: s.Places.Set}
	significant := quantitygen.OptInt{Value: s.Significant.Value, Set: s.Significant.Set}
	mode := quantitygen.OptRoundingMode{Value: quantitygen.RoundingMode(s.Mode.Value), Set: s.Mode.Set}
	var results []quantitygen.QuantityResult
	out := make([]ops.Converted, len(values))
	if from, ok := s.From.Get(); ok {
		req := &quantitygen.ConvertUnitsRequest{To: s.To, Places: places, Significant: significant, Mode: mode}
		var at []int
		for i, v := range values {
			if !ops.IsNumber(v) {
				out[i].Problem = string(ops.ProblemNotANumber)
				continue
			}
			at = append(at, i)
			req.Values = append(req.Values, quantitygen.UnitValue{Number: quantitygen.Decimal(v), Unit: from})
		}
		if len(at) == 0 {
			return out, nil
		}
		r, err := q.ConvertUnits(ctx, req)
		if err != nil {
			return nil, err
		}
		for k, i := range at {
			out[i] = converted(r.Results[k])
		}
		return out, nil
	}
	r, err := q.CalculateQuantities(ctx, &quantitygen.CalculateRequest{
		To: quantitygen.NewOptString(s.To), Places: places, Significant: significant, Mode: mode, Values: values,
	})
	if err != nil {
		return nil, err
	}
	results = r.Results
	for i := range out {
		out[i] = converted(results[i])
	}
	return out, nil
}

func converted(r quantitygen.QuantityResult) ops.Converted {
	if p, ok := r.Problem.Get(); ok {
		return ops.Converted{Problem: string(p)}
	}
	return ops.Converted{Text: r.Number.Value}
}

func dateText(p calendargen.ParsedDateText) ops.Converted {
	if !p.Valid {
		if len(p.Problems) > 0 {
			return ops.Converted{Problem: string(p.Problems[0])}
		}
		return ops.Converted{Problem: "date"}
	}
	text := ""
	if p.Date.Set {
		text = p.Date.Value.Format("2006-01-02")
		if p.Time.Set {
			text += "T"
		}
	}
	return ops.Converted{Text: text + p.Time.Value + p.Offset.Value}
}

func (d d1) Dates(ctx context.Context, s gen.DateStep, values []string) ([]ops.Converted, error) {
	c, err := d.g.calendar()
	if err != nil {
		return nil, err
	}
	out := make([]ops.Converted, len(values))
	if s.Calendar == gen.DateStepCalendarGregorian {
		req := &calendargen.ParseDateTextRequest{
			Locale:            calendargen.OptTextLocale{Value: calendargen.TextLocale(s.Locale.Value), Set: s.Locale.Set},
			Formats:           make([]calendargen.DateTextFormat, len(s.Formats)),
			TwoDigitYearStart: calendargen.OptInt{Value: s.TwoDigitYearStart.Value, Set: s.TwoDigitYearStart.Set},
			Values:            values,
		}
		for i, f := range s.Formats {
			req.Formats[i] = calendargen.DateTextFormat(f)
		}
		r, err := c.ParseDateText(ctx, req)
		if err != nil {
			return nil, err
		}
		for i, p := range r.Results {
			out[i] = dateText(p)
		}
		return out, nil
	}
	r, err := c.ParseCalendarDate(ctx, &calendargen.ParseCalendarDateRequest{
		Calendar: calendargen.Calendar(s.Calendar), Locale: calendargen.TextLocale(s.Locale.Value), Values: values,
	})
	if err != nil {
		return nil, err
	}
	for i, p := range r.Results {
		switch {
		case p.Valid && p.Date.Set:
			out[i].Text = p.Date.Value.Format("2006-01-02")
		case len(p.Problems) > 0:
			out[i].Problem = string(p.Problems[0])
		default:
			out[i].Problem = "date"
		}
	}
	return out, nil
}
