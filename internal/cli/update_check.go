package cli

import (
	"context"
	"encoding/json"
	"fmt"
	goversion "go/version"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"

	"harness-sync/internal/syncer"
)

const latestMetadata = "https://api.github.com/repos/youpele52/harness-sync/releases/latest"

var stableReleaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func checkRelease(ctx context.Context, transport http.RoundTripper, current string) (releaseMetadata, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestMetadata, nil)
	if err != nil {
		return releaseMetadata{}, false, err
	}
	req.Header.Set("User-Agent", "release-checker")
	client := &http.Client{Transport: transport, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return releaseMetadata{}, false, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return releaseMetadata{}, false, fmt.Errorf("release check returned HTTP %d", response.StatusCode)
	}
	var meta releaseMetadata
	data, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 || json.Unmarshal(data, &meta) != nil || meta.Draft || meta.Prerelease || !stableReleaseTag.MatchString(meta.Tag) || !stableReleaseTag.MatchString(current) {
		return releaseMetadata{}, false, fmt.Errorf("expected stable release metadata")
	}
	return meta, newerRelease(meta.Tag, current), nil
}

func newerRelease(tag, current string) bool {
	return stableReleaseTag.MatchString(tag) && stableReleaseTag.MatchString(current) && goversion.Compare("go"+tag[1:], "go"+current[1:]) > 0
}

// An offline check or a failed upgrade never changes the sync result.
func automaticUpdate(out io.Writer) {
	if Version == "dev" {
		return
	}
	exe, err := os.Executable()
	if err == nil {
		runAutomaticUpdate(out, exe, Version, nil)
	}
}

func runAutomaticUpdate(out io.Writer, exe, running string, transport http.RoundTripper) {
	if os.Getenv("HS_NO_UPDATE_CHECK") != "" {
		return
	}
	dir, err := preferenceDir("")
	if err != nil {
		return
	}
	settings, err := syncer.ReadNoticeSettings(dir)
	if err != nil || settings.Disabled || time.Since(time.Unix(settings.LastAttempt, 0)) < 24*time.Hour {
		return
	}
	current, _, err := syncer.InstalledRelease(exe)
	if err != nil || current == "" || current != running {
		return
	}
	claimed, err := syncer.ChangeNotices(dir, nil)
	if err != nil || !claimed {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	latest, newer, err := checkRelease(ctx, transport, current)
	if err == nil && newer {
		message(out, info, fmt.Sprintf("Updating hs %s → %s…", current, latest.Tag))
		if err := applyRelease(context.Background(), transport, exe, current, latest, out); err != nil {
			o := newOutput(out)
			if o.rich {
				o.styled(warning, "Automatic update failed: %v. Retry with:", err)
				o.command("hs update")
				_ = o.flush(out)
			} else {
				message(out, warning, fmt.Sprintf("Automatic update failed: %v. Retry with hs update.", err))
			}
		}
	}
}
