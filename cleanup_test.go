package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveOldBinaries(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "periscope.exe")
	keep := []string{exe, filepath.Join(dir, "uninstall.exe"), filepath.Join(dir, "periscope.exe.bak")}
	stale := []string{exe + ".old.1798009119135953600", exe + ".old.1798009119135953601"}
	for _, f := range append(keep, stale...) {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if n := removeOldBinaries(exe); n != len(stale) {
		t.Fatalf("removed %d files, want %d", n, len(stale))
	}
	for _, f := range stale {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s should be gone", filepath.Base(f))
		}
	}
	for _, f := range keep {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s should still exist: %v", filepath.Base(f), err)
		}
	}
}
