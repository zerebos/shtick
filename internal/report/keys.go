package report

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zerebos/shtick/internal/defs"
)

// KeyEstimate compares literal typing of an alias and its current long form.
// Extra is the additional typing from misses, separate from realized savings.
type KeyEstimate struct {
	Saved int64 `json:"saved"`
	Extra int64 `json:"extra"`
}

// keysPerUse accepts a small subset of shell syntax. Count one character
// per separator so alignment spaces in the definition cannot inflate savings.
func keysPerUse(set *defs.Set, d defs.Def) int64 {
	if d.Kind != defs.Alias || !literalWord(d.Name) || strings.Trim(d.Value, " \t") != d.Value {
		return 0
	}
	words := strings.FieldsFunc(d.Value, func(r rune) bool { return r == ' ' || r == '\t' })
	if len(words) == 0 || (set.Shell == defs.Pwsh && len(words) != 1) {
		return 0
	}
	// A nested shortcut could change the expansion. Global aliases can
	// expand even in argument position in zsh.
	if set.Defined(words[0]) {
		return 0
	}
	length := len(words) - 1
	for _, word := range words {
		if _, global := set.Globals[word]; global || !literalWord(word) {
			return 0
		}
		length += utf8.RuneCountInString(word)
	}
	return int64(max(0, length-utf8.RuneCountInString(d.Name)))
}

func literalWord(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-._/+", r) {
			return false
		}
	}
	return s != ""
}

// Estimate each row once before section ranking. A shortcut can appear in
// both top and missed, and a row limit must not change the period totals.
func (result *Result) estimateKeys(set *defs.Set) {
	for i := range result.Rows {
		r := &result.Rows[i]
		if !r.CanNudge {
			continue
		}
		perUse := keysPerUse(set, r.Def)
		if perUse == 0 {
			continue
		}
		r.Keys = &KeyEstimate{Saved: perUse * int64(r.Uses), Extra: perUse * int64(r.Missed)}
		if r.Uses+r.Missed == 0 {
			continue
		}
		if result.Keys == nil {
			result.Keys = &KeyEstimate{}
		}
		result.Keys.Saved += r.Keys.Saved
		result.Keys.Extra += r.Keys.Extra
	}
}

func (k *KeyEstimate) savedText() string {
	if k == nil {
		return "-"
	}
	return strconv.FormatInt(k.Saved, 10)
}

func (k *KeyEstimate) extraText() string {
	if k == nil {
		return "-"
	}
	return strconv.FormatInt(k.Extra, 10)
}
