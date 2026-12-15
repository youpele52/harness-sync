package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/syncer"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestUpdateReleaseChecksUseStableMetadataOnly(t *testing.T) {
	for _, tc := range []struct {
		body           string
		newer, invalid bool
	}{
		{`{"tag_name":"v0.10.0"}`, true, false},
		{`{"tag_name":"v0.9.0"}`, false, false},
		{`{"tag_name":"v0.1.0"}`, false, false},
		{`{"tag_name":"v1.0.0","draft":true}`, false, true},
		{`{"tag_name":"v1.0.0","prerelease":true}`, false, true},
		{`{"tag_name":"v1.0.0-beta.1"}`, false, true},
		{`{"tag_name":"v1.0.0/other"}`, false, true},
	} {
		transport := releaseTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.String() != latestMetadata || r.Body != nil {
				t.Fatal(r)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		_, available, err := checkRelease(context.Background(), transport, "v0.9.0")
		if available != tc.newer || (err != nil) != tc.invalid {
			t.Fatal(tc.body, available, err)
		}
	}
}
func TestUpdateNotifications(t *testing.T) {
	home := syntheticHome(t)
	dir, err := preferenceDir("")
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	for _, mode := range []string{"status", "off", "on"} {
		var out, stderr bytes.Buffer
		code := Main([]string{"update", "--auto", mode, "--json"}, &out, &stderr)
		var result updateResult
		if code != 0 || json.Unmarshal(out.Bytes(), &result) != nil || result.Status == "" {
			t.Fatal(code, out.String(), stderr.String())
		}
		if mode == "status" && (result.Status != "on" || !reflect.DeepEqual(before, snapshot(t, home))) {
			t.Fatal("status changed state or default was off")
		}
		if mode == "off" {
			if ok, err := syncer.ChangeNotices(dir, nil); err != nil || ok {
				t.Fatal(ok, err)
			}
		}
	}
	for _, want := range []bool{true, false} {
		ok, err := syncer.ChangeNotices(dir, nil)
		if err != nil || ok != want {
			t.Fatal(ok, err)
		}
	}
	var out bytes.Buffer
	if code := Main([]string{"update", "--auto", "off", "--check"}, &out, &out); code != 2 {
		t.Fatal(code)
	}
	if _, _, err := syncer.InstalledRelease(filepath.Join(home, "bin", "not-hs")); err != nil {
		t.Fatal(err)
	}
}
