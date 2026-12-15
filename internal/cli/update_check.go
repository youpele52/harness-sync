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

func checkRelease(ctx context.Context, transport http.RoundTripper, current string) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestMetadata, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("User-Agent", "release-checker")
	client := &http.Client{Transport: transport, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("release check returned HTTP %d", response.StatusCode)
	}
	var meta struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 || json.Unmarshal(data, &meta) != nil || meta.Draft || meta.Prerelease || !stableReleaseTag.MatchString(meta.Tag) || !stableReleaseTag.MatchString(current) {
		return "", false, fmt.Errorf("expected stable release metadata")
	}
	return meta.Tag, goversion.Compare("go"+meta.Tag[1:], "go"+current[1:]) > 0, nil
}

// Notices run only after successful interactive sync. No release assets are
// downloaded and an offline check cannot turn a successful sync into a failure.
func releaseNotice(out io.Writer) {
	if Version == "dev" || os.Getenv("HS_NO_UPDATE_CHECK") != "" {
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
	exe, err := os.Executable()
	if err != nil {
		return
	}
	current, err := syncer.ReleaseOrigin(exe)
	if err != nil || current == "" || current != Version {
		return
	}
	claimed, err := syncer.ChangeNotices(dir, nil)
	if err != nil || !claimed {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	latest, newer, err := checkRelease(ctx, nil, current)
	if err == nil && newer {
		fmt.Fprintf(out, "Update available: %s → %s. Run hs update for details.\n", current, latest)
	}
}
