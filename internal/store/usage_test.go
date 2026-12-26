package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/zerebos/shtick/internal/defs"
)

func checkRecords(t *testing.T, p Paths, shell defs.Shell, want ...Record) {
	t.Helper()
	got, err := p.Read(shell)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%s records = %+v, %v, want %+v", shell, got, err, want)
	}
}

func TestImportIsolation(t *testing.T) {
	p := Paths{Data: t.TempDir()}
	checkRecords(t, p, "bash")
	bash := Record{1, "bash", "used", "alias", "gs"}
	zsh := Record{2, "zsh", "missed", "function", "gs"}
	pwsh := Record{0, "pwsh", "used", "function", "GS"}
	for _, r := range []Record{bash, zsh, pwsh} {
		if err := p.Import(r.Shell, false, []Record{r}); err != nil {
			t.Fatal(err)
		}
	}
	live := Record{3, "bash", "missed", "alias", "gs"}
	next := Record{1, "bash", "used", "function", "new"}
	file, _ := p.importFile("bash")
	// Interleave a live hook after staging the new file but before rename.
	if err := publish(file, true, func(w io.Writer) error {
		if err := encode(w, []Record{next}); err != nil {
			return err
		}
		if err := p.Append([]Record{live}); err != nil {
			return err
		}
		checkRecords(t, p, "bash", live, bash)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	checkRecords(t, p, "bash", live, next)
	checkRecords(t, p, "zsh", zsh)
	checkRecords(t, p, "pwsh", pwsh)
	for _, path := range []string{p.liveFile(), file} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", info.Mode().Perm())
		}
	}
	interrupted := errors.New("interrupted")
	err := publish(file, true, func(w io.Writer) error {
		io.WriteString(w, "partial")
		return interrupted
	})
	if !errors.Is(err, interrupted) {
		t.Fatalf("publish error: %v", err)
	}
	checkRecords(t, p, "bash", live, next)
	if err := p.Import("bash", true, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Import("bash", false, []Record{bash}); err == nil {
		t.Fatal("empty import overwritten without --force")
	}
	checkRecords(t, p, "bash", live)
	checkRecords(t, p, "zsh", zsh)
	checkRecords(t, p, "pwsh", pwsh)
}

func TestConcurrentWriters(t *testing.T) {
	p := Paths{Data: t.TempDir()}
	const n = 16
	results := make(chan error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := Record{int64(i + 1), "bash", "used", "alias", "gs"}
			if err := p.Append([]Record{r}); err != nil {
				t.Error(err)
			}
			results <- p.Import("bash", false, []Record{r})
		}()
	}
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		}
	}
	got, err := p.Read("bash")
	if winners != 1 || len(got) != n+1 || err != nil {
		t.Fatalf("winners %d, records %d, error %v", winners, len(got), err)
	}
}

func TestBoundaries(t *testing.T) {
	p := Paths{Data: t.TempDir()}
	a, b := filepath.Join(p.Data, "a"), filepath.Join(p.Data, "b")
	if err := os.WriteFile(a, []byte("gst\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sh    defs.Shell
		file  string
		start int64
		want  Boundary
	}{
		{"bash", a, 100, Boundary{100, 4}},
		{"bash", a, 200, Boundary{100, 4}},
		{"bash", b, 300, Boundary{300, 0}},
		{"zsh", a, 400, Boundary{400, 4}},
	} {
		if err := p.StartTracking(tc.sh, tc.file, tc.start); err != nil {
			t.Fatal(err)
		}
		got, err := p.HistoryBoundary(tc.sh, tc.file)
		if err != nil || got != tc.want {
			t.Errorf("got %+v, %v, want %+v", got, err, tc.want)
		}
	}
}

func TestUnmarkedHistoryFallback(t *testing.T) {
	p := Paths{Data: t.TempDir()}
	if err := p.Append([]Record{
		{100, "zsh", "used", "alias", "gs"},
		{300, "bash", "used", "alias", "gs"},
		{200, "bash", "missed", "alias", "gs"},
	}); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(p.Data, "backup")
	got, err := p.HistoryBoundary(defs.Bash, backup)
	if err != nil || got != (Boundary{200, -1}) {
		t.Fatalf("expected earliest Bash event, got %+v, %v", got, err)
	}
	if err := p.StartTracking(defs.Bash, filepath.Join(p.Data, "active"), 400); err != nil {
		t.Fatal(err)
	}
	got, err = p.HistoryBoundary(defs.Bash, backup)
	if err != nil || got != (Boundary{0, -1}) {
		t.Fatalf("backup inherited a cutoff: %+v, %v", got, err)
	}
}

func TestReadSkipsMalformedAndLegacyRecords(t *testing.T) {
	p := Paths{Data: t.TempDir()}
	if err := os.WriteFile(filepath.Join(p.Data, "usage.tsv"), []byte("1\talias\tgs\thook\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkRecords(t, p, "bash")
	good := Record{10, "bash", "used", "alias", "gs"}
	if err := p.Append([]Record{good}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p.liveFile(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("invalid\n2\tbash\tbad\talias\tgs\n3\tbash\tmissed\tbad\tgs\n4\talias\tgs\thook\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	checkRecords(t, p, "bash", good)
}
