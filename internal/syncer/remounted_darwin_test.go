package syncer

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hdiutil stops a hanging call, also when a helper keeps its output open.
func hdiutil(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hdiutil", args...)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return string(out), err
}

// attachedImages lists the disks that belong to images in dir.
func attachedImages(dir string) ([]string, error) {
	info, err := hdiutil("info")
	if err != nil {
		return nil, err
	}
	var disks []string
	ours := false
	for line := range strings.Lines(info) {
		line = strings.TrimSpace(line)
		if name, path, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(name) == "image-path" {
			ours = strings.HasPrefix(strings.TrimSpace(path), dir+string(filepath.Separator))
		} else if ours && strings.HasPrefix(line, "/dev/disk") {
			disks = append(disks, strings.Fields(line)[0])
			ours = false // the first disk holds the others
		}
	}
	return disks, nil
}

// This test uses a disk image, because only a real remount shows what macOS
// changes. Anything that hdiutil cannot do here skips the test.
func TestRemountedVolumeKeepsSyncAndRollbackWorking(t *testing.T) {
	if testing.Short() {
		t.Skip("needs a disk image")
	}
	stopped := false
	run := func(args ...string) {
		t.Helper()
		if _, err := hdiutil(args...); err != nil {
			stopped = errors.Is(err, context.DeadlineExceeded)
			t.Skipf("hdiutil %s: %v", args[0], err)
		}
	}
	device := func(path string) int32 {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Sys().(*syscall.Stat_t).Dev
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	image, spare, mount := filepath.Join(dir, "home.dmg"), filepath.Join(dir, "spare.img"), filepath.Join(dir, "home")
	if err := os.Mkdir(mount, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spare, make([]byte, 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	// A stopped call may have attached its image without reporting it, so ask
	// macOS which images are left.
	t.Cleanup(func() {
		if stopped {
			time.Sleep(2 * time.Second)
		}
		disks, err := attachedImages(dir)
		if err != nil {
			t.Errorf("check for attached images in %s: %v", dir, err)
		}
		for _, disk := range disks {
			if _, err := hdiutil("detach", "-force", disk); err != nil {
				t.Errorf("%s is still attached: %v", disk, err)
			}
		}
	})
	attach := func() { run("attach", "-nobrowse", "-owners", "on", "-mountpoint", mount, image) }
	run("create", "-size", "50m", "-fs", "APFS", "-volname", "hs-test", image)
	attach()
	base := filepath.Join(mount, "home")
	for _, name := range []string{"kept", "dropped"} {
		writeFixture(t, filepath.Join(base, "source", "skills", name, "SKILL.md"))
	}
	checkRemounted(t, base, false, func() {
		t.Helper()
		before := device(mount)
		run("detach", "-force", mount)
		// A small spare disk takes the free number, or gives it back. Another
		// disk can do the same during a restart.
		disks, err := attachedImages(dir)
		if err != nil {
			t.Skip("hdiutil info:", err)
		}
		if len(disks) == 0 {
			run("attach", "-nomount", "-imagekey", "diskimage-class=CRawDiskImage", spare)
		} else {
			run("detach", disks[0])
		}
		attach()
		if device(mount) == before {
			t.Skip("the device number did not change")
		}
	})
}
