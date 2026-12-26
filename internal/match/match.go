// Package match finds which aliases and functions a typed line used, and
// which ones it could have used.
package match

import (
	"sort"
	"strings"

	"github.com/zerebos/shtick/internal/defs"
	"github.com/zerebos/shtick/internal/shparse"
)

// EventKind is what happened.
type EventKind string

const (
	Used   EventKind = "used"
	Missed EventKind = "missed"
)

// Event is one use or missed use of a definition.
type Event struct {
	Kind EventKind
	Def  defs.Kind
	Name string
	// Expansion is the text the user typed instead (Missed only).
	Expansion string
}

type template struct {
	def    defs.Def
	cmds   []shparse.Command
	prefix bool // last command may have extra args
	words  int  // total template words, for specificity
}

// Matcher holds templates for a definition set. Parsing every body on every
// command is the slow part of the hook, so definitions are grouped by their
// first token and only the groups a typed line could hit get compiled.
type Matcher struct {
	set      *defs.Set
	sh       shparse.Dialect
	byFirst  map[string][]defs.Def
	compiled map[string][]template
	// byFold finds aliases and functions by lowercased name, for shells
	// whose command names are case-insensitive.
	aliasFold, funcFold map[string]defs.Def
	skippedAliases      map[string]bool
}

// New indexes a definition set.
func New(set *defs.Set) *Matcher {
	m := &Matcher{
		set:      set,
		sh:       shparse.ForShell(string(set.Shell)),
		byFirst:  map[string][]defs.Def{},
		compiled: map[string][]template{},
	}
	if m.sh.CaseInsensitive {
		m.aliasFold, m.funcFold = map[string]defs.Def{}, map[string]defs.Def{}
		for n, d := range set.Aliases {
			m.aliasFold[strings.ToLower(n)] = d
		}
		for n, d := range set.Functions {
			m.funcFold[strings.ToLower(n)] = d
		}
	}
	for _, d := range set.Skipped {
		if d.Kind == defs.Alias {
			if m.skippedAliases == nil {
				m.skippedAliases = make(map[string]bool)
			}
			m.skippedAliases[m.fold(d.Name)] = true
		}
	}
	for _, src := range []map[string]defs.Def{set.Aliases, set.Functions} {
		for _, d := range src {
			if m.Shadowed(d) {
				continue
			}
			if f := m.fold(firstToken(d.Value)); f != "" {
				m.byFirst[f] = append(m.byFirst[f], d)
			}
		}
	}
	return m
}

// Shadowed reports whether invoking a function by name would run an
// alias instead. Even an untracked PowerShell built-in can hide a function.
func (m *Matcher) Shadowed(d defs.Def) bool {
	if d.Kind != defs.Function {
		return false
	}
	_, alias := m.alias(d.Name)
	_, global := m.set.Globals[d.Name]
	return alias || global || m.skippedAliases[m.fold(d.Name)]
}

// fold normalizes a command word for lookups.
func (m *Matcher) fold(w string) string {
	if m.sh.CaseInsensitive {
		return strings.ToLower(w)
	}
	return w
}

func (m *Matcher) alias(name string) (defs.Def, bool) {
	if m.aliasFold != nil {
		d, ok := m.aliasFold[strings.ToLower(name)]
		return d, ok
	}
	d, ok := m.set.Aliases[name]
	return d, ok
}

func (m *Matcher) function(name string) (defs.Def, bool) {
	if m.funcFold != nil {
		d, ok := m.funcFold[strings.ToLower(name)]
		return d, ok
	}
	d, ok := m.set.Functions[name]
	return d, ok
}

// firstToken is a cheap guess at a body's first word. It may be wrong for
// quoted first words, which then simply never match.
func firstToken(v string) string {
	v = strings.TrimLeft(v, " \t\r\n")
	if strings.HasPrefix(v, "&") {
		return "&" // PowerShell call operator
	}
	if i := strings.IndexAny(v, " \t\r\n;|&"); i >= 0 {
		return v[:i]
	}
	return v
}

func (m *Matcher) templatesFor(word string) []template {
	word = m.fold(word)
	if ts, ok := m.compiled[word]; ok {
		return ts
	}
	var ts []template
	for _, d := range m.byFirst[word] {
		t, ok := compile(d)
		if ok {
			ts = append(ts, t)
		}
	}
	// deterministic order for ties
	sort.Slice(ts, func(i, j int) bool { return ts[i].def.Name < ts[j].def.Name })
	m.compiled[word] = ts
	return ts
}

func aliasTemplate(d defs.Def) (template, bool) {
	sh := shparse.ForShell(string(d.Shell))
	cmds := sh.Split(d.Value)
	t := template{def: d, cmds: cmds, prefix: true}
	for _, c := range cmds {
		if len(sh.Strip(c)) == 0 {
			return template{}, false
		}
		t.words += len(c.Words)
	}
	// Only worth a nudge if the alias is shorter than what it replaces.
	if len(d.Name) >= len(expansion(t)) {
		return template{}, false
	}
	return t, true
}

// FunctionTemplate turns a function body into a template if it is a plain
// sequence of commands, optionally ending with "$@". Bodies with control flow,
// local variables, or positional parameters other than a trailing "$@" are not
// templates.
func FunctionTemplate(d defs.Def) (template, bool) {
	rules := rulesFor(d.Shell)
	parsed := rules.dialect.Split(d.Value)
	if len(parsed) == 0 {
		return template{}, false
	}
	t := template{def: d, cmds: parsed}
	for ci, c := range parsed {
		if rules.isControl(c.Words[0]) {
			return template{}, false
		}
		words := c.Words
		if ci == len(parsed)-1 && rules.argsTail.MatchString(words[len(words)-1].Raw) {
			t.prefix = true
			words = words[:len(words)-1]
			t.cmds[ci].Words = words
		}
		if len(words) == 0 {
			return template{}, false
		}
		for _, w := range words {
			if rules.positional.MatchString(w.Raw) {
				return template{}, false
			}
		}
		t.words += len(words)
	}
	return t, true
}

func compile(d defs.Def) (template, bool) {
	switch d.Kind {
	case defs.Alias:
		return aliasTemplate(d)
	case defs.Function:
		return FunctionTemplate(d)
	}
	return template{}, false
}

// Nudgeable reports whether the matcher can build a template for a definition.
func Nudgeable(d defs.Def) bool {
	t, ok := compile(d)
	// The lazy index must also be able to find this template.
	return ok && firstToken(d.Value) == t.cmds[0].Words[0].Text
}

// CanNudge also checks whether a shortcut is reachable in this shell.
func (m *Matcher) CanNudge(d defs.Def) bool {
	return !m.Shadowed(d) && Nudgeable(d)
}

// Line returns the events for one typed line.
func (m *Matcher) Line(line string) []Event {
	events, _ := m.Match(m.sh.Split(line))
	return events
}

// Match returns events for a parsed line and marks each command covered by
// a used alias or function or by a missed shortcut, including multi-command spans.
func (m *Matcher) Match(cmds []shparse.Command) ([]Event, []bool) {
	var events []Event
	covered := make([]bool, len(cmds))

	for i, c := range cmds {
		for _, w := range c.Words {
			if g, ok := m.set.Globals[w.Text]; ok && w.Raw == w.Text {
				events = append(events, Event{Kind: Used, Def: defs.Global, Name: g.Name})
			}
		}
		s := m.sh.Strip(c)
		if len(s) == 0 {
			continue
		}
		word := s[0]
		if word.Raw != word.Text || strings.HasPrefix(word.Raw, "\\") {
			continue // quoting a command word disables alias expansion
		}
		if d, ok := m.alias(word.Text); ok {
			events = append(events, Event{Kind: Used, Def: defs.Alias, Name: d.Name})
			covered[i] = true
		} else if d, ok := m.function(word.Text); ok && !m.Shadowed(d) {
			events = append(events, Event{Kind: Used, Def: defs.Function, Name: d.Name})
			covered[i] = true
		}
	}

	type cand struct {
		t          template
		start, end int // command span [start, end)
	}
	var cands []cand
	// Keep modifiers here so templates starting with sudo or noglob match literally.
	for start, cmd := range cmds {
		for _, t := range m.templatesFor(cmd.Words[0].Text) {
			if start+len(t.cmds) <= len(cmds) && m.matchAt(t, cmds, covered, start) {
				cands = append(cands, cand{t: t, start: start, end: start + len(t.cmds)})
			}
		}
	}
	// most specific first, then accept non-overlapping spans
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].t.words > cands[j].t.words })
	var missed []cand
	for _, c := range cands {
		free := true
		for k := c.start; k < c.end; k++ {
			if covered[k] {
				free = false
				break
			}
		}
		if !free {
			continue
		}
		for k := c.start; k < c.end; k++ {
			covered[k] = true
		}
		missed = append(missed, c)
	}
	sort.Slice(missed, func(i, j int) bool { return missed[i].start < missed[j].start })
	for _, c := range missed {
		events = append(events, Event{
			Kind:      Missed,
			Def:       c.t.def.Kind,
			Name:      c.t.def.Name,
			Expansion: expansion(c.t),
		})
	}
	return events, covered
}

func (m *Matcher) matchAt(t template, typed []shparse.Command, used []bool, start int) bool {
	for k, cmd := range t.cmds {
		i := start + k
		if used[i] || (k > 0 && typed[i].Before != cmd.Before) {
			return false
		}
		got, want := typed[i].Words, cmd.Words
		last := k == len(t.cmds)-1
		if len(got) < len(want) {
			return false
		}
		if !(last && t.prefix) && len(got) != len(want) {
			return false
		}
		for j := range want {
			if got[j].Text != want[j].Text && !(j == 0 && m.sh.CaseInsensitive && strings.EqualFold(got[j].Text, want[j].Text)) {
				return false
			}
		}
	}
	return true
}

func expansion(t template) string {
	var b strings.Builder
	for i, c := range t.cmds {
		if i > 0 {
			if c.Before != ";" {
				b.WriteByte(' ')
			}
			b.WriteString(c.Before)
			b.WriteByte(' ')
		}
		b.WriteString(c.String())
	}
	return b.String()
}
