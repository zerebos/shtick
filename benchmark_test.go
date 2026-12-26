package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// benchmarkHook builds a mixed dump with many shortcuts sharing a first token.
// Use an isolated log so benchmarks never change the user's usage counts.
func benchmarkHook(b *testing.B, pairs int) string {
	b.Helper()
	dir := b.TempDir()
	b.Setenv("SHTICK_DATA_DIR", filepath.Join(dir, "data"))
	b.Setenv("SHTICK_STATE_DIR", filepath.Join(dir, "state"))
	b.Setenv("SHTICK_IGNORE", "")
	b.Setenv("SHTICK_IGNORE_SOURCES", "")
	b.Setenv("SHTICK_NUDGE", "0")
	var dump strings.Builder
	for i := range pairs {
		fmt.Fprintf(&dump, "alias\x00gs%d\x00\x00git switch branch%d\x00", i, i)
		fmt.Fprintf(&dump, "function\x00dc%d\x00/home/me/.zshrc\x00docker compose run svc%d \"$@\"\x00", i, i)
	}
	file := filepath.Join(dir, "defs")
	if err := os.WriteFile(file, []byte(dump.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	return file
}

// BenchmarkHook includes loading the dump, matching and any live log write.
func BenchmarkHook(b *testing.B) {
	for _, pairs := range []int{60, 300} {
		for _, tc := range []struct{ name, line string }{
			{"unmatched", "echo hello"}, {"used", "gs1"}, {"missed", "docker compose run svc1 --rm"},
		} {
			b.Run(fmt.Sprintf("%d/%s", 2*pairs, tc.name), func(b *testing.B) {
				file := benchmarkHook(b, pairs)
				args := []string{"hook", "--defs", file, "--", tc.line}
				b.ReportAllocs()
				for b.Loop() {
					run(args, io.Discard, io.Discard, time.Now())
				}
			})
		}
	}
}

// BenchmarkHookProcess also includes starting the executable, as a plugin does.
func BenchmarkHookProcess(b *testing.B) {
	file := benchmarkHook(b, 60)
	exe := filepath.Join(b.TempDir(), "shtick")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		b.Fatalf("%v: %s", err, out)
	}
	for b.Loop() {
		if err := exec.Command(exe, "hook", "--defs", file, "--", "docker compose run svc1 --rm").Run(); err != nil {
			b.Fatal(err)
		}
	}
}
