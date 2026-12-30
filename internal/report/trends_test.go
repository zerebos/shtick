package report

import (
	"errors"
	"io"
	"testing"

	"github.com/zerebos/shtick/internal/defs"
	"github.com/zerebos/shtick/internal/store"
)

func TestTrendBoundaries(t *testing.T) {
	w := &Window{Start: 101, End: 110}
	if prev := w.Previous(); prev.Start != 91 || prev.End != 100 {
		t.Fatalf("previous window: %+v", prev)
	}
	if prev := (Window{Start: 23, End: 23}).Previous(); prev.Start != 22 || prev.End != 22 {
		t.Fatalf("previous second: %+v", prev)
	}
	set := &defs.Set{Shell: defs.Pwsh, Aliases: map[string]defs.Def{
		"Gs": {Name: "Gs", Kind: defs.Alias, Value: "Get-Status", Shell: defs.Pwsh},
	}}
	var recs []store.Record
	for _, ts := range []int64{0, 90, 91, 100, 101, 110, 111} {
		r := store.Record{Shell: defs.Pwsh, Kind: defs.Alias, Name: "GS", Outcome: "used", Time: ts}
		if ts == 91 {
			r.Outcome = "missed"
		}
		recs = append(recs, r)
	}
	recs = append(recs,
		store.Record{Time: 99, Shell: defs.Bash, Kind: defs.Alias, Name: "Gs", Outcome: "used"},
		store.Record{Time: 108, Shell: defs.Pwsh, Kind: defs.Function, Name: "Gs", Outcome: "used"},
	)
	v := Select("trends", set, recs, w, 0)
	if len(v.Trends) != 1 || v.Events != 2 || v.PreviousEvents != 2 || v.Undated != 1 {
		t.Fatalf("samples: %+v", v)
	}
	tr := v.Trends[0]
	if tr.Previous.LastUsed != 100 || tr.Previous.LastMissed != 91 || tr.Current.LastUsed != 110 || changeText(tr) != "+50.0 pp" {
		t.Fatalf("trend: %+v", tr)
	}
}

func TestTrendChanges(t *testing.T) {
	row := func(used, missed int) Row { return Row{Uses: used, Missed: missed, CanNudge: true} }
	for _, tc := range []struct {
		before, now Row
		want        string
	}{
		{row(1, 2), row(2, 1), "+33.3 pp"},
		{row(2, 1), row(1, 2), "-33.3 pp"},
		{row(0, 1), row(0, 4), "0 pp"},
		{row(0, 0), row(1, 0), "-"},
		{row(1, 0), row(0, 0), "-"},
		{Row{Uses: 1}, Row{Uses: 2}, "-"},
	} {
		if got := changeText(Trend{Current: tc.now, Previous: tc.before}); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestJSONWriteFailure(t *testing.T) {
	if err := (Printer{W: brokenWriter{}}).JSON(View{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error: %v", err)
	}
}
