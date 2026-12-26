// Package report turns the usage log into tables.
package report

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/zerebos/shtick/internal/defs"
	"github.com/zerebos/shtick/internal/match"
	"github.com/zerebos/shtick/internal/store"
)

// Row is one definition with its counts.
type Row struct {
	Def        defs.Def
	Uses       int
	LastUsed   int64
	Missed     int
	LastMissed int64
	CanNudge   bool
	Keys       *KeyEstimate
}

// Adoption is the fraction of observed opportunities taken. A shortcut
// whose long form cannot be detected has no measurable adoption rate.
func (r Row) Adoption() (float64, bool) {
	total := r.Uses + r.Missed
	if !r.CanNudge || total == 0 {
		return 0, false
	}
	return float64(r.Uses) / float64(total), true
}

// Result holds counts across the current shell's definitions.
type Result struct {
	Rows    []Row
	Keys    *KeyEstimate
	Events  int // uses and misses for current definitions before any row limit
	Undated int // excluded when filtering by time
}

// Build joins the log with the current definitions. Names that no longer exist
// are dropped.
func Build(set *defs.Set, recs []store.Record, window *Window) Result {
	current, _ := aggregate(set, recs, window, nil)
	return current
}

// aggregate joins both periods to the same definitions in one pass. The
// returned slices have matching indices even for shortcuts with no events.
func aggregate(set *defs.Set, recs []store.Record, window, previous *Window) (Result, Result) {
	var result, prior Result
	type identity struct {
		kind defs.Kind
		name string
	}
	key := func(k defs.Kind, name string) identity {
		if set.Shell.CaseInsensitive() {
			name = strings.ToLower(name)
		}
		return identity{k, name}
	}
	all := set.All() // sorted by name and kind
	result.Rows = make([]Row, len(all))
	rows := make(map[identity]int, len(all))
	m := match.New(set)
	for i, d := range all {
		result.Rows[i] = Row{Def: d, CanNudge: m.CanNudge(d)}
		rows[key(d.Kind, d.Name)] = i
	}
	if previous != nil {
		prior.Rows = append([]Row(nil), result.Rows...)
	}
	for _, r := range recs {
		if r.Shell != set.Shell {
			continue
		}
		i, ok := rows[key(r.Kind, r.Name)]
		if !ok {
			continue
		}
		target := &result
		if window != nil {
			if r.Time == 0 {
				result.Undated++
				continue
			}
			if r.Time < window.Start || r.Time > window.End {
				if previous == nil || r.Time < previous.Start || r.Time > previous.End {
					continue
				}
				target = &prior
			}
		}
		row := &target.Rows[i]
		switch r.Outcome {
		case match.Missed:
			row.Missed++
			row.LastMissed = max(row.LastMissed, r.Time)
		case match.Used:
			row.Uses++
			row.LastUsed = max(row.LastUsed, r.Time)
		default:
			continue
		}
		target.Events++
	}
	result.estimateKeys(set)
	if previous != nil {
		prior.estimateKeys(set)
	}
	return result, prior
}

// Top returns used rows, most used first.
func Top(rows []Row, n int) []Row {
	out := []Row{}
	for _, r := range rows {
		if r.Uses > 0 {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Uses != out[j].Uses {
			return out[i].Uses > out[j].Uses
		}
		return out[i].LastUsed > out[j].LastUsed
	})
	return limit(out, n)
}

// Unused returns rows never used, aliases first.
func Unused(rows []Row) []Row {
	out := []Row{}
	for _, r := range rows {
		if r.Uses == 0 {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Def.Kind != out[j].Def.Kind {
			return out[i].Def.Kind < out[j].Def.Kind
		}
		return out[i].Def.Name < out[j].Def.Name
	})
	return out
}

// MissedRows returns rows you typed the long form of, most missed first.
func MissedRows(rows []Row, n int) []Row {
	out := []Row{}
	for _, r := range rows {
		if r.Missed > 0 {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Missed != out[j].Missed {
			return out[i].Missed > out[j].Missed
		}
		return out[i].Def.Name < out[j].Def.Name
	})
	return limit(out, n)
}

func limit(rows []Row, n int) []Row {
	if n > 0 && len(rows) > n {
		return rows[:n]
	}
	return rows
}

// Printer writes tables.
type Printer struct {
	W      io.Writer
	Now    time.Time
	Window *Window
}

func (p Printer) tab() *tabwriter.Writer {
	return tabwriter.NewWriter(p.W, 0, 0, 2, ' ', 0)
}

// When formats a timestamp as a short relative age.
func (p Printer) When(ts int64) string {
	if ts <= 0 {
		return "-"
	}
	d := p.Now.Sub(time.Unix(ts, 0))
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return time.Unix(ts, 0).Format("2006-01-02")
	}
}

// sample describes the events used for the entire report, before ranking.
func (p Printer) sample(result View) {
	if p.Window == nil {
		return
	}
	fmt.Fprintf(p.W, "%s | %d dated %s | %d undated %s excluded\n",
		p.Window.Label, result.Events, eventWord(result.Events), result.Undated, eventWord(result.Undated))
}

func eventWord(n int) string {
	if n == 1 {
		return "event"
	}
	return "events"
}

func adoption(r Row) string {
	rate, ok := r.Adoption()
	switch {
	case !ok:
		return "-"
	case rate > 0 && rate < 0.01:
		return "<1%"
	case rate > 0.99 && rate < 1:
		return ">99%"
	default:
		return fmt.Sprintf("%.0f%%", rate*100)
	}
}

// Top prints the most used table.
func (p Printer) Top(rows []Row) {
	if len(rows) == 0 {
		if p.Window != nil {
			fmt.Fprintln(p.W, "no shortcut uses in this period")
		} else {
			fmt.Fprintln(p.W, "no shortcut uses recorded yet")
		}
		return
	}
	w := p.tab()
	fmt.Fprintln(w, "NAME\tKIND\tUSES\tMISSED\tADOPTION\tLAST USED\tEST SAVED")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%s\t%s\t%s\n", r.Def.Name, r.Def.Kind, r.Uses, r.Missed, adoption(r), p.When(r.LastUsed), r.Keys.savedText())
	}
	w.Flush()
}

// Unused prints the never used table.
func (p Printer) Unused(rows []Row) {
	if len(rows) == 0 {
		fmt.Fprintln(p.W, "everything has been used at least once")
		return
	}
	w := p.tab()
	fmt.Fprintln(w, "NAME\tKIND\tDEFINITION")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\n", r.Def.Name, r.Def.Kind, Summary(r.Def, 48))
	}
	w.Flush()
}

// Missed prints the long form table.
func (p Printer) Missed(rows []Row) {
	if len(rows) == 0 {
		fmt.Fprintln(p.W, "no missed shortcuts")
		return
	}
	w := p.tab()
	fmt.Fprintln(w, "NAME\tKIND\tMISSED\tUSES\tADOPTION\tEST EXTRA\tYOU TYPED")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%s\t%s\t%s\n", r.Def.Name, r.Def.Kind, r.Missed, r.Uses, adoption(r), r.Keys.extraText(), Summary(r.Def, 48))
	}
	w.Flush()
}

// Defs prints what is tracked, and optionally what is skipped.
func (p Printer) Defs(set *defs.Set, skipped bool) {
	w := p.tab()
	fmt.Fprintln(w, "NAME\tKIND\tNUDGE\tSOURCE")
	m := match.New(set)
	for _, d := range set.All() {
		nudge := "yes"
		if !m.CanNudge(d) {
			nudge = "no"
		}
		if d.Kind == defs.Global {
			nudge = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", d.Name, d.Kind, nudge, tilde(d.Source))
	}
	w.Flush()
	if !skipped {
		fmt.Fprintf(p.W, "\n%d skipped (use --skipped to list)\n", len(set.Skipped))
		return
	}
	fmt.Fprintln(p.W)
	w = p.tab()
	fmt.Fprintln(w, "SKIPPED\tKIND\tREASON")
	for _, s := range set.Skipped {
		fmt.Fprintf(w, "%s\t%s\t%s\n", s.Name, s.Kind, s.Reason)
	}
	w.Flush()
}

// Summary is a one line view of a definition.
func Summary(d defs.Def, width int) string {
	v := strings.Join(strings.Fields(d.Value), " ")
	if d.Kind == defs.Function {
		v = "{ " + v + " }"
	}
	if r := []rune(v); len(r) > width {
		v = string(r[:width-1]) + "…"
	}
	return v
}

func tilde(p string) string {
	if p == "" {
		return "-"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}
