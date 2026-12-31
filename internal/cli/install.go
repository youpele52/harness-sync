package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"harness-sync/internal/syncer"
	harnessskill "harness-sync/skills/harness-sync"
)

func installRelease(args []string, out, stderr io.Writer) int {
	if len(args) != 3 || args[1] != Version || !filepath.IsAbs(args[0]) {
		fmt.Fprintln(stderr, "Installer and release version do not match.")
		return 2
	}
	mode := os.Getenv("HS_UPGRADE")
	if mode != "" && mode != "0" && mode != "1" {
		fmt.Fprintln(stderr, "HS_UPGRADE must be 0 or 1.")
		return 2
	}
	dir, err := preferenceDir(os.Getenv("HS_STATE_DIR"))
	if err != nil {
		return skillFail(stderr, err)
	}
	if _, err = harnessskill.Digest(); err != nil {
		return skillFail(stderr, err)
	}
	refresh := func() error {
		if code := runSkillOperation("update", []string{"--yes", "--state-dir", dir}, out, stderr, nil); code != 0 {
			return fmt.Errorf("hs %s is installed, but skill refresh failed. Inspect hs skill status and retry hs skill update --state-dir %q.", Version, dir)
		}
		return nil
	}
	path, err := syncer.InstallRelease(filepath.Clean(args[0]), dir, Version, args[2], mode == "1", refresh)
	if err != nil {
		return skillFail(stderr, err)
	}
	if newOutput(out).tty {
		path = terminalText(path)
	}
	fmt.Fprintf(out, "Installed hs %s at %s\n", Version, path)
	if mode != "1" {
		fmt.Fprintln(out, "Read the bundled guide: hs skill\nInstall it explicitly: hs skill install")
	}
	return 0
}
