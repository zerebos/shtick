package store

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zerebos/shtick/internal/defs"
	"github.com/zerebos/shtick/internal/match"
)

// Record deliberately has no field for the command line or expansion.
// The file identifies the source (live or imported).
type Record struct {
	Time    int64
	Shell   defs.Shell
	Outcome match.EventKind
	Kind    defs.Kind
	Name    string
}

func (p Paths) liveFile() string { return filepath.Join(p.Data, "v2", "live.tsv") }

func (p Paths) importFile(shell defs.Shell) (string, error) {
	if validShell(shell) {
		return filepath.Join(p.Data, "v2", "history-"+string(shell)+".tsv"), nil
	}
	return "", fmt.Errorf("unsupported shell %q", shell)
}

func validShell(shell defs.Shell) bool {
	return shell == defs.Zsh || shell == defs.Bash || shell == defs.Pwsh
}

func (r Record) valid() bool {
	return validShell(r.Shell) &&
		(r.Outcome == match.Used || r.Outcome == match.Missed) &&
		(r.Kind == defs.Alias || r.Kind == defs.Global || r.Kind == defs.Function) &&
		r.Time >= 0 && r.Name != "" && !strings.ContainsAny(r.Name, "\t\n\r")
}

func encode(w io.Writer, recs []Record) error {
	for _, r := range recs {
		if !r.valid() {
			return errors.New("invalid usage record")
		}
		if _, err := fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", r.Time, r.Shell, r.Outcome, r.Kind, r.Name); err != nil {
			return err
		}
	}
	return nil
}

// Append writes one hook invocation in a single O_APPEND write. It never
// reads the log and never shares a writable file with an import.
func (p Paths) Append(recs []Record) error {
	if len(recs) == 0 {
		return nil
	}
	var b bytes.Buffer
	if err := encode(&b, recs); err != nil {
		return err
	}
	file := p.liveFile()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b.Bytes())
	return errors.Join(err, f.Close())
}

// Read combines live events and the current import for one shell.
func (p Paths) Read(shell defs.Shell) ([]Record, error) {
	file, err := p.importFile(shell)
	if err != nil {
		return nil, err
	}
	var recs []Record
	for _, path := range []string{p.liveFile(), file} {
		err := scan(path, shell, func(r Record) { recs = append(recs, r) })
		if err != nil {
			return nil, err
		}
	}
	return recs, nil
}

func scan(path string, shell defs.Shell, visit func(Record)) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\t")
		if len(parts) != 5 || parts[1] != string(shell) {
			continue
		}
		ts, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			continue
		}
		r := Record{ts, shell, match.EventKind(parts[2]), defs.Kind(parts[3]), parts[4]}
		if r.valid() {
			visit(r)
		}
	}
	return sc.Err()
}

// Import publishes a complete snapshot. Even an empty file records a
// completed import, so import and --force have the same rules for zero hits.
func (p Paths) Import(shell defs.Shell, force bool, recs []Record) error {
	file, err := p.importFile(shell)
	if err != nil {
		return err
	}
	err = publish(file, force, func(w io.Writer) error {
		for _, r := range recs {
			if r.Shell != shell {
				return errors.New("history record has the wrong shell")
			}
		}
		return encode(w, recs)
	})
	if !force && errors.Is(err, os.ErrExist) {
		return errors.New("history was already imported; use --force to redo it")
	}
	return err
}

// publish stages a private file in its destination directory. Link provides
// create-if-absent even when two shells race to publish their first import.
func publish(path string, replace bool, write func(io.Writer) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	buf := bufio.NewWriter(tmp)
	err = write(buf)
	if err == nil {
		err = buf.Flush()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if replace {
		return os.Rename(tmp.Name(), path)
	}
	return os.Link(tmp.Name(), path)
}
