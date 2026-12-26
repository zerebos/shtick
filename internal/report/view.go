package report

import (
	"fmt"
	"sort"

	"github.com/zerebos/shtick/internal/defs"
	"github.com/zerebos/shtick/internal/store"
)

// View holds the selected sections in display order. Text and JSON share
// the same ranking, row limits, and sample totals. An unrequested section
// is nil, while a requested section with no matches is an empty slice.
type View struct {
	Command                         string
	Shell                           defs.Shell
	Window, PreviousWindow          *Window
	Events, Undated, PreviousEvents int
	Keys, PreviousKeys              *KeyEstimate
	Top, Unused, Missed             []Row
	Trends                          []Trend
}

// Select requires a dated window for trends. Other reports default to all time.
func Select(command string, set *defs.Set, recs []store.Record, window *Window, n int) View {
	v := View{Command: command, Shell: set.Shell, Window: window}
	if command == "trends" {
		v.PreviousWindow = window.Previous()
	}
	current, previous := aggregate(set, recs, window, v.PreviousWindow)
	v.Events, v.Undated = current.Events, current.Undated
	v.Keys, v.PreviousKeys = current.Keys, previous.Keys
	if command == "report" || command == "top" {
		v.Top = Top(current.Rows, n)
	}
	if command == "report" || command == "unused" {
		v.Unused = Unused(current.Rows)
	}
	if command == "report" || command == "missed" {
		v.Missed = MissedRows(current.Rows, n)
	}
	if command == "trends" {
		v.PreviousEvents = previous.Events
		v.Trends = trends(current.Rows, previous.Rows, n)
	}
	return v
}

type Trend struct {
	Current, Previous Row
}

func (t Trend) observations() int {
	return t.Current.Uses + t.Current.Missed + t.Previous.Uses + t.Previous.Missed
}

// Change returns percentage points, calculated before rounding either rate.
func (t Trend) Change() (float64, bool) {
	now, ok := t.Current.Adoption()
	before, wasOK := t.Previous.Adoption()
	if !ok || !wasOK {
		return 0, false
	}
	return (now - before) * 100, true
}

func trends(current, previous []Row, n int) []Trend {
	out := []Trend{}
	for i, r := range current {
		t := Trend{Current: r, Previous: previous[i]}
		if t.observations() > 0 {
			out = append(out, t)
		}
	}
	// Keep high-volume shortcuts visible ahead of a single-use swing.
	// Ties preserve the original name and kind order.
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].observations() > out[j].observations()
	})
	if n > 0 && len(out) > n {
		return out[:n]
	}
	return out
}

func (p Printer) Text(v View) {
	p.Window = v.Window
	if v.Command == "trends" {
		p.trends(v)
		return
	}
	p.sample(v)
	switch v.Command {
	case "top":
		p.Top(v.Top)
	case "unused":
		p.Unused(v.Unused)
	case "missed":
		p.Missed(v.Missed)
	case "report":
		if v.Keys != nil {
			fmt.Fprintf(p.W, "Simple aliases (estimated) | %d keys saved | %d more possible\n", v.Keys.Saved, v.Keys.Extra)
		}
		fmt.Fprintln(p.W, "Most used")
		p.Top(v.Top)
		if v.Window == nil {
			fmt.Fprintln(p.W, "\nNever used")
		} else {
			fmt.Fprintln(p.W, "\nUnused in this period")
		}
		p.Unused(v.Unused)
		fmt.Fprintln(p.W, "\nTyped the long way")
		p.Missed(v.Missed)
	}
}

func changeText(t Trend) string {
	d, ok := t.Change()
	switch {
	case !ok:
		return "-"
	case d == 0:
		return "0 pp"
	case d > 0 && d < 0.1:
		return "+<0.1 pp"
	case d < 0 && d > -0.1:
		return "-<0.1 pp"
	default:
		return fmt.Sprintf("%+.1f pp", d)
	}
}

func (p Printer) trends(v View) {
	fmt.Fprintf(p.W, "%s | %d previous %s | %d current %s | %d undated excluded\n",
		v.Window.Label, v.PreviousEvents, eventWord(v.PreviousEvents), v.Events, eventWord(v.Events), v.Undated)
	if len(v.Trends) == 0 {
		fmt.Fprintln(p.W, "no shortcut activity in either period")
		return
	}
	w := p.tab()
	fmt.Fprintln(w, "NAME\tKIND\tPREV USE/MISS\tPREV %\tNOW USE/MISS\tNOW %\tCHANGE")
	for _, t := range v.Trends {
		a, b := t.Previous, t.Current
		fmt.Fprintf(w, "%s\t%s\t%d/%d\t%s\t%d/%d\t%s\t%s\n", b.Def.Name, b.Def.Kind,
			a.Uses, a.Missed, adoption(a), b.Uses, b.Missed, adoption(b), changeText(t))
	}
	w.Flush()
}
