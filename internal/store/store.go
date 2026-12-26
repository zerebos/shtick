// Package store keeps shtick's usage log and per shell definition dumps.
// Everything is local files; nothing leaves the machine.
package store

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Paths are the files shtick uses.
type Paths struct {
	Data  string // usage log lives here
	State string // defs dumps live here
}

// DefaultPaths honors SHTICK_DATA_DIR and SHTICK_STATE_DIR, then the XDG
// variables, then ~/.local/share and ~/.local/state. On Windows the fallback
// is %LOCALAPPDATA%\shtick (data) and %LOCALAPPDATA%\shtick\state. The
// PowerShell plugin repeats this logic; keep them in step.
func DefaultPaths() Paths {
	home, _ := os.UserHomeDir()
	local := ""
	if runtime.GOOS == "windows" {
		local = os.Getenv("LOCALAPPDATA")
	}
	pick := func(own, xdg, fallback, win string) string {
		if v := os.Getenv(own); v != "" {
			return v
		}
		if v := os.Getenv(xdg); v != "" {
			return filepath.Join(v, "shtick")
		}
		if local != "" {
			return filepath.Join(local, "shtick", win)
		}
		return filepath.Join(home, fallback, "shtick")
	}
	return Paths{
		Data:  pick("SHTICK_DATA_DIR", "XDG_DATA_HOME", ".local/share", ""),
		State: pick("SHTICK_STATE_DIR", "XDG_STATE_HOME", ".local/state", "state"),
	}
}

// DefsDir holds one dump per shell.
func (p Paths) DefsDir() string { return filepath.Join(p.State, "defs") }

// LatestDefs returns the newest dump in the defs directory, for running
// reports outside the plugin's wrapper.
func (p Paths) LatestDefs() (string, error) {
	entries, err := os.ReadDir(p.DefsDir())
	if err != nil {
		return "", err
	}
	var best string
	var bestT time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".defs") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if best == "" || info.ModTime().After(bestT) {
			best, bestT = filepath.Join(p.DefsDir(), e.Name()), info.ModTime()
		}
	}
	if best == "" {
		return "", os.ErrNotExist
	}
	return best, nil
}

// PruneDefs deletes dumps whose shell is gone, along with that shell's
// scratch files (<pid>.defs.tmp, <pid>.defs.line). It returns how many dumps
// it removed.
func (p Paths) PruneDefs() int {
	entries, err := os.ReadDir(p.DefsDir())
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		pidStr, rest, ok := strings.Cut(e.Name(), ".defs")
		if !ok || (rest != "" && !strings.HasPrefix(rest, ".")) {
			continue
		}
		pid, err := strconv.Atoi(pidStr)
		if err != nil || pid <= 0 {
			continue
		}
		if alive(pid) {
			continue
		}
		if os.Remove(filepath.Join(p.DefsDir(), e.Name())) == nil && rest == "" {
			n++
		}
	}
	return n
}
