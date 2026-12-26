package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/zerebos/shtick/internal/defs"
	"github.com/zerebos/shtick/internal/store"
)

func TestBuildAndSections(t *testing.T) {
	s := &defs.Set{
		Shell:     defs.Zsh,
		Aliases:   map[string]defs.Def{"gst": {Kind: defs.Alias, Name: "gst", Value: "git status"}, "ll": {Kind: defs.Alias, Name: "ll", Value: "ls -la"}},
		Globals:   map[string]defs.Def{},
		Functions: map[string]defs.Def{"gco": {Kind: defs.Function, Name: "gco", Value: "git checkout \"$@\""}, "old": {Kind: defs.Function, Name: "old", Value: "echo"}},
	}
	recs := []store.Record{
		{Shell: defs.Zsh, Time: 10, Kind: "alias", Outcome: "used", Name: "gst"},
		{Shell: defs.Zsh, Time: 20, Kind: "alias", Outcome: "used", Name: "gst"},
		{Shell: defs.Zsh, Time: 15, Kind: "function", Outcome: "used", Name: "gco"},
		{Shell: defs.Zsh, Time: 30, Kind: "function", Outcome: "missed", Name: "gco"},
		{Shell: defs.Zsh, Time: 31, Kind: "function", Outcome: "missed", Name: "gco"},
		{Shell: defs.Zsh, Time: 40, Kind: "alias", Outcome: "used", Name: "deleted"}, // no longer defined
	}
	rows := Build(s, recs, nil).Rows
	top := Top(rows, 0)
	if len(top) != 2 || top[0].Def.Name != "gst" || top[0].Uses != 2 || top[0].LastUsed != 20 {
		t.Errorf("top = %+v", top)
	}
	un := Unused(rows)
	if len(un) != 2 || un[0].Def.Name != "ll" || un[1].Def.Name != "old" {
		t.Errorf("unused = %+v", un)
	}
	mi := MissedRows(rows, 0)
	if len(mi) != 1 || mi[0].Def.Name != "gco" || mi[0].Missed != 2 {
		t.Errorf("missed = %+v", mi)
	}

	var b bytes.Buffer
	p := Printer{W: &b, Now: time.Unix(20+3*3600, 0)}
	p.Top(top)
	if !strings.Contains(b.String(), "gst   alias     2     0       100%      3h ago") {
		t.Errorf("top table:\n%s", b.String())
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	p := Printer{Now: now}
	for ts, want := range map[int64]string{
		0:                                 "-",
		now.Add(-30 * time.Second).Unix(): "just now",
		now.Add(-5 * time.Minute).Unix():  "5m ago",
		now.Add(-50 * time.Hour).Unix():   "2d ago",
		now.AddDate(0, -6, 0).Unix():      "2026-05-23",
	} {
		if got := p.When(ts); got != want {
			t.Errorf("When(%d) = %q, want %q", ts, got, want)
		}
	}
}

func TestSummary(t *testing.T) {
	d := defs.Def{Kind: defs.Function, Value: "\tcd ~/src\n\tls"}
	if got := Summary(d, 40); got != "{ cd ~/src ls }" {
		t.Errorf("got %q", got)
	}
	if got := Summary(defs.Def{Kind: defs.Alias, Value: strings.Repeat("a", 60)}, 10); got != "aaaaaaaaa…" {
		t.Errorf("got %q", got)
	}
}

func TestDefsAliasEligibility(t *testing.T) {
	s := &defs.Set{Aliases: map[string]defs.Def{
		"mylist": {Kind: defs.Alias, Name: "mylist", Value: "ls"},
		"ll":     {Kind: defs.Alias, Name: "ll", Value: "ls -la"},
		"noop":   {Kind: defs.Alias, Name: "noop", Value: ""},
		"ab":     {Kind: defs.Alias, Name: "ab", Value: "cd"},
	}}
	var b bytes.Buffer
	Printer{W: &b}.Defs(s, false)
	got := strings.Join(strings.Fields(b.String()), " ")
	for _, want := range []string{"mylist alias no", "ll alias yes", "noop alias no", "ab alias no"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestReportIdentity(t *testing.T) {
	set := &defs.Set{
		Shell:     defs.Pwsh,
		Aliases:   map[string]defs.Def{"Gs": {Name: "Gs", Kind: defs.Alias}},
		Functions: map[string]defs.Def{"gs": {Name: "gs", Kind: defs.Function}},
	}
	rows := Build(set, []store.Record{
		{Shell: defs.Pwsh, Kind: defs.Alias, Outcome: "used", Name: "GS", Time: 1},
		{Shell: defs.Pwsh, Kind: defs.Function, Outcome: "missed", Name: "GS", Time: 2},
		{Shell: defs.Bash, Kind: defs.Alias, Outcome: "missed", Name: "Gs", Time: 3},
	}, nil).Rows
	if len(rows) != 2 || rows[0].Uses != 1 || rows[0].Missed != 0 || rows[1].Missed != 1 || rows[1].LastMissed != 2 {
		t.Fatalf("unexpected attribution: %+v", rows)
	}
}

func TestAdoption(t *testing.T) {
	for _, tc := range []struct {
		uses, missed int
		want         string
	}{
		{0, 0, "-"},
		{0, 18, "0%"},
		{980, 20, "98%"},
		{1, 2, "33%"},
		{2, 1, "67%"},
		{1, 0, "100%"},
		{1, 999, "<1%"},
		{999, 1, ">99%"},
	} {
		r := Row{CanNudge: true, Uses: tc.uses, Missed: tc.missed}
		if got := adoption(r); got != tc.want {
			t.Errorf("%d uses, %d misses: got %q, want %q", tc.uses, tc.missed, got, tc.want)
		}
	}
}

func TestUnmeasurableAdoption(t *testing.T) {
	set := &defs.Set{
		Shell: defs.Zsh,
		Aliases: map[string]defs.Def{
			"gs":     {Kind: defs.Alias, Name: "gs", Value: "git status"},
			"mylist": {Kind: defs.Alias, Name: "mylist", Value: "ls"},
		},
		Functions: map[string]defs.Def{"gs": {Kind: defs.Function, Name: "gs", Value: "git stash"}},
		Globals:   map[string]defs.Def{"G": {Kind: defs.Global, Name: "G", Value: "| grep"}},
	}
	var records []store.Record
	for _, d := range set.All() {
		records = append(records, store.Record{Shell: set.Shell, Name: d.Name, Kind: d.Kind, Outcome: "used"})
	}
	for _, row := range Build(set, records, nil).Rows {
		want := "-"
		if row.Def.Kind == defs.Alias && row.Def.Name == "gs" {
			want = "100%"
		}
		if row.Uses != 1 || adoption(row) != want {
			t.Errorf("%+v: adoption %q, want %q", row, adoption(row), want)
		}
	}
}

func TestSince(t *testing.T) {
	zone := time.FixedZone("UTC+0530", 19800)
	now := time.Date(2026, 3, 2, 4, 10, 0, 123, zone)
	for value, start := range map[string]time.Time{
		"90m":        now.Add(-90 * time.Minute),
		"1h30m":      now.Add(-90 * time.Minute),
		"7d":         now.Add(-7 * 24 * time.Hour),
		"2w":         now.Add(-14 * 24 * time.Hour),
		"2026-03-02": time.Date(2026, 3, 2, 0, 0, 0, 0, zone),
	} {
		w, err := Since(value, now)
		if err != nil || w.Start != start.Unix() || w.End != now.Unix() {
			t.Errorf("Since(%q) = %+v, %v, want %v through %v", value, w, err, start, now)
		}
	}
	for _, value := range []string{"", "7", "0d", "0s", "-1h", "-1d", "500ms", "1.5w", "1mo", "99999999d", "18446744073709551615w", "2026-02-29", "2026-03-03"} {
		if w, err := Since(value, now); err == nil {
			t.Errorf("unexpected window for %q: %+v", value, w)
		}
	}
}

func TestWindowCountsOnlyCurrentDefinitions(t *testing.T) {
	set := &defs.Set{
		Shell:   defs.Pwsh,
		Aliases: map[string]defs.Def{"GS": {Kind: defs.Alias, Name: "GS", Value: "Get-Status"}},
	}
	recs := []store.Record{
		{Shell: defs.Pwsh, Kind: defs.Alias, Name: "gs", Outcome: "used", Time: 0},
		{Shell: defs.Pwsh, Kind: defs.Alias, Name: "gs", Outcome: "used", Time: 99},
		{Shell: defs.Pwsh, Kind: defs.Alias, Name: "gs", Outcome: "used", Time: 100},
		{Shell: defs.Pwsh, Kind: defs.Alias, Name: "Gs", Outcome: "missed", Time: 200},
		{Shell: defs.Pwsh, Kind: defs.Alias, Name: "GS", Outcome: "used", Time: 201},
		{Shell: defs.Pwsh, Kind: defs.Function, Name: "gs", Outcome: "missed", Time: 0},
		{Shell: defs.Bash, Kind: defs.Alias, Name: "gs", Outcome: "missed", Time: 0},
		{Shell: defs.Pwsh, Kind: defs.Alias, Name: "gone", Outcome: "missed", Time: 150},
	}
	got := Build(set, recs, &Window{Start: 100, End: 200})
	row := got.Rows[0]
	if got.Events != 2 || got.Undated != 1 || row.LastUsed != 100 || row.LastMissed != 200 || adoption(row) != "50%" {
		t.Fatalf("window: %+v", got)
	}
	all := Build(set, recs, nil)
	if all.Events != 5 || all.Undated != 0 || adoption(all.Rows[0]) != "80%" {
		t.Fatalf("all time: %+v", all)
	}
}
