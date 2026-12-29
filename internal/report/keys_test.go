package report

import (
	"testing"

	"github.com/zerebos/shtick/internal/defs"
	"github.com/zerebos/shtick/internal/store"
)

func TestKeysPerUse(t *testing.T) {
	for _, tc := range []struct {
		shell       defs.Shell
		name, value string
		want        int64
	}{
		{defs.Zsh, "gst", "git status", 7},
		{defs.Bash, "ll", "ls   -la", 4},
		{defs.Bash, "gs", "git\tstatus --short", 16},
		{defs.Pwsh, "k", "kubectl", 6},
		{defs.Pwsh, "gs", "git status", 0}, // aliases only name commands
		{defs.Zsh, "é", "git état", 7},     // code points, not UTF-8 bytes
		{defs.Zsh, "ll", "ls", 0},
		{defs.Zsh, "list", "ls", 0},
		{defs.Zsh, "gs", "git status ", 0},
		{defs.Zsh, "gs", "g status", 0},
		{defs.Zsh, "gs", "git status G", 0},
		{defs.Bash, "gs", "git status && echo ok", 0},
		{defs.Bash, "gs", "git status\necho ok", 0},
		{defs.Bash, "gs", "git status >log", 0},
		{defs.Bash, "gs", "git status # comment", 0},
		{defs.Bash, "gs", "git status *", 0},
		{defs.Zsh, "ec", "echo 'a b'", 0},
		{defs.Zsh, "ec", "echo $HOME", 0},
		{defs.Zsh, "ec", "echo $(pwd)", 0},
		{defs.Zsh, "ec", "echo a\\ b", 0},
	} {
		set := &defs.Set{Shell: tc.shell,
			Aliases: map[string]defs.Def{"g": {Kind: defs.Alias, Name: "g", Value: "git"}},
			Globals: map[string]defs.Def{"G": {Kind: defs.Global, Name: "G", Value: "| grep"}},
		}
		d := defs.Def{Kind: defs.Alias, Shell: tc.shell, Name: tc.name, Value: tc.value}
		if got := keysPerUse(set, d); got != tc.want {
			t.Errorf("%s %s=%q: got %d, want %d", tc.shell, tc.name, tc.value, got, tc.want)
		}
	}
}

func TestKeyEstimateEligibility(t *testing.T) {
	set := &defs.Set{
		Shell: defs.Zsh,
		Aliases: map[string]defs.Def{
			"ll":   {Kind: defs.Alias, Name: "ll", Value: "ls -la"},
			"sync": {Kind: defs.Alias, Name: "sync", Value: "git fetch && git status"},
		},
		Functions: map[string]defs.Def{"gst": {Kind: defs.Function, Name: "gst", Value: "git status"}},
		Globals:   map[string]defs.Def{"G": {Kind: defs.Global, Name: "G", Value: "grep"}},
	}
	records := []store.Record{
		{Shell: defs.Zsh, Kind: defs.Alias, Name: "sync", Outcome: "used"},
		{Shell: defs.Zsh, Kind: defs.Function, Name: "gst", Outcome: "missed"},
		{Shell: defs.Zsh, Kind: defs.Global, Name: "G", Outcome: "used"},
	}
	got := Build(set, records, nil)
	if got.Keys != nil || got.Events != 3 {
		t.Fatalf("unsupported activity should have no total: %+v", got)
	}
	for _, r := range got.Rows {
		if r.Def.Name == "ll" {
			if r.Keys == nil || *r.Keys != (KeyEstimate{}) {
				t.Fatalf("unused simple alias: %+v", r.Keys)
			}
		} else if r.Keys != nil {
			t.Errorf("unexpected estimate for %s: %+v", r.Def.Name, r.Keys)
		}
	}
}
