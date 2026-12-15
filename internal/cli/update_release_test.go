package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/syncer"
)

func fixtureAsset(data []byte) releaseAsset {
	return releaseAsset{Name: platformAsset(), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data)), Size: int64(len(data))}
}
func fixtureResponse(data []byte) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}
}

func TestUpdateRejectsInvalidDownloads(t *testing.T) {
	dir := t.TempDir()
	asset := fixtureAsset([]byte("expected"))
	metadata := releaseMetadata{Tag: "v1.0.0", Assets: []releaseAsset{asset}}
	for _, bad := range []string{"modified", "short", "expected-extra"} {
		transport := releaseTransport(func(r *http.Request) (*http.Response, error) { return fixtureResponse([]byte(bad)), nil })
		stage := filepath.Join(dir, bad)
		if _, err := downloadRelease(context.Background(), transport, metadata, stage); err == nil {
			t.Fatal("accepted invalid asset", bad)
		}
	}
	for _, dest := range []string{"http://github.com/file", "https://github.com.evil.invalid/file", "https://example.invalid/"} {
		transport := releaseTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "github.com" {
				t.Fatal("followed unsafe redirect")
			}
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {dest}}, Body: http.NoBody}, nil
		})
		if _, err := downloadRelease(context.Background(), transport, metadata, filepath.Join(dir, "redirect")); err == nil {
			t.Fatal("redirect accepted", dest)
		}
	}
	noFetch := releaseTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid metadata triggered download")
		return nil, nil
	})
	for _, items := range [][]releaseAsset{nil, {asset, asset}, {{Name: asset.Name, Size: asset.Size}}, {{Name: asset.Name, Size: 1 << 30, Digest: asset.Digest}}} {
		metadata.Assets = items
		if _, err := downloadRelease(context.Background(), noFetch, metadata, filepath.Join(dir, "invalid")); err == nil {
			t.Fatal("bad metadata accepted")
		}
	}
}

func TestUpdateAutomaticRelease(t *testing.T) {
	tmp := t.TempDir()
	build := func(tag string) (string, []byte) {
		path := filepath.Join(tmp, executableName(tag))
		cmd := exec.Command("go", "build", "-mod=readonly", "-ldflags", "-X harness-sync/internal/cli.Version="+tag, "-o", path, "../../cmd/hs")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture build %v: %s", err, output)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return path, data
	}
	old, original := build("v0.0.1")
	_, replacement := build("v0.0.2")
	home := syntheticHome(t)
	bin := filepath.Join(home, "bin")
	path := filepath.Join(bin, executableName("hs"))
	custom := filepath.Join(home, "custom state")
	t.Setenv("HS_STATE_DIR", custom)
	t.Setenv("HS_UPGRADE", "0")
	t.Setenv("HS_NO_UPDATE_CHECK", "")
	cmd := exec.Command(old, "__install-release", bin, "v0.0.1", fmt.Sprintf("%x", sha256.Sum256(original)))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare: %v: %s", err, output)
	}
	t.Setenv("HS_STATE_DIR", filepath.Join(home, "wrong state"))
	meta := releaseMetadata{Tag: "v0.0.2", Assets: []releaseAsset{fixtureAsset(replacement)}}
	body, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	transport := releaseTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		switch r.URL.String() {
		case latestMetadata:
			return fixtureResponse(body), nil
		case "https://github.com/youpele52/harness-sync/releases/download/v0.0.2/" + platformAsset():
			return fixtureResponse(replacement), nil
		}
		t.Fatal(r.URL)
		return nil, nil
	})
	var output bytes.Buffer
	t.Setenv("HS_NO_UPDATE_CHECK", "1")
	runAutomaticUpdate(&output, path, "v0.0.1", transport)
	if requests != 0 {
		t.Fatal("suppressed update made a request")
	}
	t.Setenv("HS_NO_UPDATE_CHECK", "")
	runAutomaticUpdate(&output, path, "v0.0.1", transport)
	current, stateDir, err := syncer.InstalledRelease(path)
	if err != nil || current != "v0.0.2" || stateDir != custom || strings.Contains(output.String(), "failed") {
		t.Fatal(current, stateDir, err, output.String())
	}
	runAutomaticUpdate(&output, path, current, transport)
	if requests != 2 {
		t.Fatalf("expected one metadata request and one binary, got %d", requests)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, replacement) {
		t.Fatal("unexpected installed binary", err)
	}
}
