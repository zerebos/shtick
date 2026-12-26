package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/zerebos/shtick/internal/defs"
)

// Boundary is the beginning of live tracking for one shell and history
// path. Timestamped histories use Start. Plain histories use Size.
type Boundary struct {
	Start int64
	Size  int64 // -1 when the initial size is unknown
}

func (p Paths) boundaryFile(shell defs.Shell, file string) (string, error) {
	if !validShell(shell) {
		return "", fmt.Errorf("unsupported shell %q", shell)
	}
	path, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	// Avoid storing profile paths or putting user-supplied paths in filenames.
	key := fmt.Sprintf("%x.mark", sha256.Sum256([]byte(path)))
	return filepath.Join(p.Data, "v2", "starts", string(shell), key), nil
}

// StartTracking runs once at shell startup. It only stats the history file.
// Concurrent shells keep the first successfully published boundary.
func (p Paths) StartTracking(shell defs.Shell, file string, ts int64) error {
	path, err := p.boundaryFile(shell, file)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var size int64
	info, err := os.Stat(file)
	if err == nil {
		if !info.Mode().IsRegular() {
			return nil
		}
		size = info.Size()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err = publish(path, false, func(w io.Writer) error {
		_, err := fmt.Fprintf(w, "%d\t%d\n", ts, size)
		return err
	})
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}

func (p Paths) HistoryBoundary(shell defs.Shell, file string) (Boundary, error) {
	path, err := p.boundaryFile(shell, file)
	if err != nil {
		return Boundary{}, err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		var b Boundary
		if _, err := fmt.Sscan(string(data), &b.Start, &b.Size); err != nil || b.Start <= 0 || b.Size < 0 {
			return Boundary{}, fmt.Errorf("invalid history boundary in %s", path)
		}
		return b, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return Boundary{}, err
	}
	// Older running plugins and direct hook calls have no startup mark.
	// Only fall back to this shell's events if it has no marked history
	// files. A separate backup must not inherit another file's cutoff.
	b := Boundary{Size: -1}
	if _, err := os.Stat(filepath.Dir(path)); errors.Is(err, os.ErrNotExist) {
		err = scan(p.liveFile(), shell, func(r Record) {
			if b.Start == 0 || r.Time < b.Start {
				b.Start = r.Time
			}
		})
		return b, err
	} else if err != nil {
		return Boundary{}, err
	}
	return b, nil
}
