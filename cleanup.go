package main

import (
	"os"
	"path/filepath"
	"time"
)

// After an update, the Wails updater renames the previous executable to
// "<exe>.old.<timestamp>" because Windows can't delete a running program.
// It only sweeps those files during the next update, so Periscope removes
// them itself shortly after starting, once the old process is gone.

const oldBinaryCleanupDelay = 10 * time.Second

func scheduleOldBinaryCleanup() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	time.AfterFunc(oldBinaryCleanupDelay, func() { removeOldBinaries(exe) })
}

// removeOldBinaries deletes "<exe>.old.*" files next to exe and returns how
// many it removed. Files still in use are left for the next start.
func removeOldBinaries(exe string) int {
	matches, err := filepath.Glob(exe + ".old.*")
	if err != nil {
		return 0
	}
	removed := 0
	for _, m := range matches {
		if os.Remove(m) == nil {
			removed++
		}
	}
	return removed
}
