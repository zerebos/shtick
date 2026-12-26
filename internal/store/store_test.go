package store

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestDefsFiles(t *testing.T) {
	p := Paths{Data: t.TempDir(), State: t.TempDir()}
	os.MkdirAll(p.DefsDir(), 0o700)
	self := filepath.Join(p.DefsDir(), strconv.Itoa(os.Getpid())+".defs")
	dead := filepath.Join(p.DefsDir(), "999999999.defs")
	os.WriteFile(dead, nil, 0o600)
	os.WriteFile(dead+".line", nil, 0o600)
	os.WriteFile(self, nil, 0o600)
	os.WriteFile(self+".line", nil, 0o600)
	if n := p.PruneDefs(); n != 1 {
		t.Errorf("pruned %d, want 1", n)
	}
	if _, err := os.Stat(dead + ".line"); err == nil {
		t.Error("dead shell's scratch file left behind")
	}
	if _, err := os.Stat(self + ".line"); err != nil {
		t.Error("live shell's scratch file removed")
	}
	got, err := p.LatestDefs()
	if err != nil || got != self {
		t.Errorf("latest = %q %v", got, err)
	}
}

func TestDefaultPathsEnv(t *testing.T) {
	t.Setenv("SHTICK_DATA_DIR", "/x/data")
	t.Setenv("SHTICK_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "/x/state")
	p := DefaultPaths()
	if p.Data != "/x/data" || p.State != "/x/state/shtick" {
		t.Errorf("got %+v", p)
	}
}
