package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readJSON(t *testing.T, now time.Time, args ...string) map[string]json.RawMessage {
	t.Helper()
	out, stderr, code := call(t, now, append(args, "--json")...)
	var doc map[string]json.RawMessage
	if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &doc) != nil {
		t.Fatalf("%v: code %d, stdout %q, stderr %q", args, code, out, stderr)
	}
	for _, private := range []string{"git status", "checkout", "private-argument", "/home/z", "echo hi"} {
		if strings.Contains(out, private) {
			t.Fatalf("leaked %q: %s", private, out)
		}
	}
	if string(doc["version"]) != "1" || string(doc["command"]) != fmt.Sprintf("%q", args[0]) || string(doc["shell"]) != `"zsh"` {
		t.Fatalf("metadata: %s", out)
	}
	return doc
}

func TestTrendsCLI(t *testing.T) {
	defs := setup(t)
	t.Setenv("SHTICK_DEFS", defs)
	now := time.Unix(1800000000, 0)
	hist := filepath.Join(t.TempDir(), "hist")
	prev := now.Add(-9 * 24 * time.Hour).Unix()
	data := fmt.Sprintf("gst\n: %[1]d:0;gst\n: %[1]d:0;git status\n: %[1]d:0;never\n", prev)
	if err := os.WriteFile(hist, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := call(t, now, "import", "--histfile", hist); code != 0 {
		t.Fatal(stderr)
	}
	for _, cmd := range []string{"gst private-argument", "gst", "gst", "git status", "git checkout private-argument"} {
		call(t, now, "hook", "--", cmd)
	}
	out, stderr, code := call(t, now, "trends")
	if code != 0 || stderr != "" {
		t.Fatal(code, stderr)
	}
	got := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{
		"Last 7d | 3 previous events | 5 current events | 1 undated excluded",
		"gst alias 1/1 50% 3/1 75% +25.0 pp",
		"gco function 0/0 - 0/1 0% -",
		"never function 1/0 100% 0/0 - -",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	doc := readJSON(t, now, "trends", "--since", "7d", "-n", "1")
	if string(doc["events"]) != "5" || string(doc["previous_events"]) != "3" || string(doc["undated_excluded"]) != "1" ||
		string(doc["window"]) != `{"start":1799395200,"end":1800000000}` || string(doc["previous_window"]) != `{"start":1798790399,"end":1799395199}` {
		t.Fatalf("trend metadata: %s", doc)
	}
	var rows []struct {
		Name              string
		Change            json.RawMessage `json:"change_pp"`
		Current, Previous struct {
			Uses, Misses int
			Adoption     json.RawMessage
		}
	}
	if err := json.Unmarshal(doc["trends"], &rows); err != nil || len(rows) != 1 {
		t.Fatal(err, string(doc["trends"]))
	}
	r := rows[0]
	if r.Name != "gst" || string(r.Change) != "25" || string(r.Previous.Adoption) != "0.5" || string(r.Current.Adoption) != "0.75" || r.Current.Uses != 3 || r.Current.Misses != 1 {
		t.Fatalf("trend: %s", doc["trends"])
	}
	doc = readJSON(t, now, "trends", "-n", "0")
	rows = nil
	if err := json.Unmarshal(doc["trends"], &rows); err != nil || len(rows) != 3 {
		t.Fatal(err, string(doc["trends"]))
	}
	if rows[1].Name != "gco" || string(rows[1].Change) != "null" || string(rows[2].Change) != "null" ||
		string(rows[1].Previous.Adoption) != "null" || string(rows[1].Current.Adoption) != "0" {
		t.Fatalf("one-sided observations: %s", doc["trends"])
	}
	all := readJSON(t, now, "report", "-n", "1")
	if string(all["window"]) != "null" || string(all["events"]) != "9" || string(all["undated_excluded"]) != "0" || !strings.Contains(string(all["top"]), `"uses":5`) {
		t.Fatalf("all-time sample: %s", all)
	}
}

func TestJSONSections(t *testing.T) {
	t.Setenv("SHTICK_DEFS", setup(t))
	now := time.Unix(1800000000, 0)
	for _, cmd := range []string{"report", "top", "missed", "unused", "trends"} {
		doc := readJSON(t, now, cmd)
		for _, section := range []string{"top", "missed", "unused", "trends"} {
			want := cmd == section || (cmd == "report" && section != "trends")
			raw, present := doc[section]
			if present != want {
				t.Fatalf("%s: unexpected sections %s", cmd, doc)
			}
			if !present {
				continue
			}
			if section == "unused" {
				if strings.Count(string(raw), `"adoption":null`) != 3 || strings.Count(string(raw), `"last_used":null`) != 3 {
					t.Fatalf("unused: %s", raw)
				}
			} else if string(raw) != "[]" {
				t.Fatalf("%s: expected empty %s, got %s", cmd, section, raw)
			}
		}
		if cmd == "trends" && string(doc["previous_events"]) != "0" {
			t.Fatalf("empty period: %s", doc)
		}
	}
	out, stderr, code := call(t, now, "trends", "--json", "--since", "0d")
	if code == 0 || out != "" || !strings.Contains(stderr, "--since") {
		t.Fatalf("invalid filter: %d %q %q", code, out, stderr)
	}
}

func TestEstimatedKeysCLI(t *testing.T) {
	setup(t)
	defs := writeDefs(t, t.TempDir(), [4]string{"alias", "gst", "", "git status"}, [4]string{"alias", "gco", "", "git checkout"}, [4]string{"function", "foo", "", "echo hi"})
	t.Setenv("SHTICK_DEFS", defs)
	t.Setenv("SHTICK_NUDGE", "0")
	now := time.Unix(1800000000, 0)
	for _, line := range []string{"gst", "gst private-argument", "gst", "git status -s", "git checkout main", "foo"} {
		call(t, now, "hook", "--", line)
	}
	call(t, now.Add(-9*24*time.Hour), "hook", "--", "gco")
	out, stderr, code := call(t, now, "report", "--since", "7d")
	if code != 0 || stderr != "" {
		t.Fatal(code, stderr)
	}
	got := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{
		"21 keys saved | 16 more possible",
		"gst alias 3 1 75% just now 21",
		"foo function 1 0 100% just now -",
		"gst alias 1 3 75% 7 git status",
		"gco alias 1 0 0% 9 git checkout",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	doc := readJSON(t, now, "trends", "--since", "7d", "-n", "1")
	if string(doc["estimated_keys"]) != `{"saved":21,"extra":16}` || string(doc["previous_estimated_keys"]) != `{"saved":9,"extra":0}` {
		t.Fatalf("window totals must include rows outside -n: %s", doc)
	}
	if !strings.Contains(string(doc["trends"]), `"estimated_keys":{"saved":21,"extra":7}`) || !strings.Contains(string(doc["trends"]), `"estimated_keys":{"saved":0,"extra":0}`) {
		t.Fatalf("per-period estimates: %s", doc["trends"])
	}
	all := readJSON(t, now, "report", "-n", "0")
	if string(all["estimated_keys"]) != `{"saved":30,"extra":16}` || !strings.Contains(string(all["top"]), `"estimated_keys":null`) {
		t.Fatalf("all-time estimates: %s", all)
	}
	empty := readJSON(t, now.Add(24*time.Hour), "trends", "--since", "1h")
	if string(empty["estimated_keys"]) != "null" || string(empty["previous_estimated_keys"]) != "null" {
		t.Fatalf("empty samples: %s", empty)
	}
}
