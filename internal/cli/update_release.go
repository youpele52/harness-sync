package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"harness-sync/internal/syncer"
)

type releaseAsset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

type releaseMetadata struct {
	Tag        string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}

func platformAsset() string { return executableName("hs-" + runtime.GOOS + "-" + runtime.GOARCH) }

func releaseRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil {
		return fmt.Errorf("unsafe release redirect")
	}
	switch req.URL.Host {
	case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return nil
	}
	return fmt.Errorf("unexpected release redirect host")
}

func downloadRelease(ctx context.Context, transport http.RoundTripper, meta releaseMetadata, stage string) (string, error) {
	if !stableReleaseTag.MatchString(meta.Tag) || meta.Draft || meta.Prerelease {
		return "", fmt.Errorf("not a stable release")
	}
	name := platformAsset()
	var asset releaseAsset
	for _, candidate := range meta.Assets {
		if candidate.Name == name {
			if asset.Name != "" {
				return "", fmt.Errorf("duplicate platform asset")
			}
			asset = candidate
		}
	}
	raw, ok := strings.CutPrefix(asset.Digest, "sha256:")
	hash, err := hex.DecodeString(raw)
	if !ok || err != nil || len(hash) != sha256.Size || asset.Size <= 0 || asset.Size > 128<<20 {
		return "", fmt.Errorf("missing or invalid release digest or size for %s", name)
	}
	url := "https://github.com/youpele52/harness-sync/releases/download/" + meta.Tag + "/" + name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 45 * time.Second, Transport: transport, CheckRedirect: releaseRedirect}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not download release asset")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release asset returned HTTP %d", resp.StatusCode)
	}
	file, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, h), io.LimitReader(resp.Body, asset.Size+1))
	closeErr := file.Close()
	if err != nil || closeErr != nil || n != asset.Size || hex.EncodeToString(h.Sum(nil)) != raw {
		return "", fmt.Errorf("release checksum or size mismatch; nothing installed")
	}
	return raw, os.Chmod(stage, 0700)
}

func applyRelease(ctx context.Context, transport http.RoundTripper, path, current string, meta releaseMetadata, log io.Writer) error {
	if !newerRelease(meta.Tag, current) {
		return fmt.Errorf("not a newer stable release")
	}
	dir := filepath.Dir(path)
	tmp, err := os.MkdirTemp(dir, ".hs-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	staged := filepath.Join(tmp, platformAsset())
	defer os.Remove(staged)
	hash, err := downloadRelease(ctx, transport, meta, staged)
	if err != nil {
		return err
	}
	installed, stateDir, err := syncer.InstalledRelease(path)
	if err != nil || installed != current {
		return fmt.Errorf("installed binary changed during update; check again")
	}
	// The verified replacement owns publication and refreshes its own bundle.
	// Do not interrupt it halfway through a transaction on a network timeout.
	cmd := exec.Command(staged, "__install-release", dir, meta.Tag, hash)
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.Dir = tmp
	cmd.Env = append(os.Environ(), "HS_UPGRADE=1")
	if stateDir != "" {
		cmd.Env = append(cmd.Env, "HS_STATE_DIR="+stateDir)
	}
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("upgrade failed; check hs --version and hs skill status: %w", err)
	}
	installed, _, err = syncer.InstalledRelease(path)
	if err != nil || installed != meta.Tag {
		return fmt.Errorf("could not verify updated installation")
	}
	return nil
}
