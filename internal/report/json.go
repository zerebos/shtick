package report

import (
	"encoding/json"

	"github.com/zerebos/shtick/internal/defs"
)

// Export only usage metadata. A defs.Def also contains the expansion or
// function body and its source path, which must stay out of JSON.
type jsonReport struct {
	Version         int         `json:"version"`
	Command         string      `json:"command"`
	Shell           defs.Shell  `json:"shell"`
	Window          *Window     `json:"window"`
	Events          int         `json:"events"`
	UndatedExcluded int         `json:"undated_excluded"`
	PreviousWindow  *Window     `json:"previous_window,omitempty"`
	PreviousEvents  *int        `json:"previous_events,omitempty"`
	Top             []jsonRow   `json:"top,omitzero"`
	Unused          []jsonRow   `json:"unused,omitzero"`
	Missed          []jsonRow   `json:"missed,omitzero"`
	Trends          []jsonTrend `json:"trends,omitzero"`
}

type jsonCounts struct {
	Uses       int      `json:"uses"`
	Misses     int      `json:"misses"`
	Adoption   *float64 `json:"adoption"`
	LastUsed   *int64   `json:"last_used"`
	LastMissed *int64   `json:"last_missed"`
}

type jsonRow struct {
	Name     string    `json:"name"`
	Kind     defs.Kind `json:"kind"`
	CanNudge bool      `json:"can_nudge"`
	jsonCounts
}

type jsonTrend struct {
	Name     string     `json:"name"`
	Kind     defs.Kind  `json:"kind"`
	CanNudge bool       `json:"can_nudge"`
	Previous jsonCounts `json:"previous"`
	Current  jsonCounts `json:"current"`
	ChangePP *float64   `json:"change_pp"`
}

func counts(r Row) jsonCounts {
	c := jsonCounts{Uses: r.Uses, Misses: r.Missed}
	if rate, ok := r.Adoption(); ok {
		c.Adoption = &rate
	}
	if r.LastUsed != 0 {
		c.LastUsed = &r.LastUsed
	}
	if r.LastMissed != 0 {
		c.LastMissed = &r.LastMissed
	}
	return c
}

func jsonRows(rows []Row) []jsonRow {
	if rows == nil {
		return nil
	}
	out := make([]jsonRow, len(rows))
	for i, r := range rows {
		out[i] = jsonRow{r.Def.Name, r.Def.Kind, r.CanNudge, counts(r)}
	}
	return out
}

// JSON writes one document. Requested sections are arrays even when empty.
func (p Printer) JSON(v View) error {
	doc := jsonReport{
		Version: 1, Command: v.Command, Shell: v.Shell, Window: v.Window,
		Events: v.Events, UndatedExcluded: v.Undated,
		Top: jsonRows(v.Top), Unused: jsonRows(v.Unused), Missed: jsonRows(v.Missed),
	}
	if v.Trends != nil {
		doc.PreviousWindow, doc.PreviousEvents = v.PreviousWindow, &v.PreviousEvents
		doc.Trends = make([]jsonTrend, len(v.Trends))
		for i, t := range v.Trends {
			r := t.Current
			row := jsonTrend{
				Name: r.Def.Name, Kind: r.Def.Kind, CanNudge: r.CanNudge,
				Current: counts(r), Previous: counts(t.Previous),
			}
			if d, ok := t.Change(); ok {
				row.ChangePP = &d
			}
			doc.Trends[i] = row
		}
	}
	return json.NewEncoder(p.W).Encode(doc)
}
