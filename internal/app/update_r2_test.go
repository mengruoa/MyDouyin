package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUpdateChannelFor(t *testing.T) {
	cases := []struct {
		version, channel string
	}{
		{"0.4.5", updateChannelStable},
		{"v0.5.0", updateChannelStable},
		{"0.5.0-alpha", updateChannelAlpha},
		{"v0.5.0-beta.1", updateChannelAlpha},
		{"0.5.0-rc.1", updateChannelAlpha},
	}
	for _, c := range cases {
		if got := updateChannelFor(c.version); got != c.channel {
			t.Fatalf("updateChannelFor(%q) = %q, want %q", c.version, got, c.channel)
		}
	}
}

// The R2 manifest of the running build's channel is asked first; its notes,
// version and asset URLs make the release.
func TestR2UpdateCheckReadsChannelManifest(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/alpha/latest.json":
			fmt.Fprint(w, `{
				"schema": 1, "channel": "alpha", "version": "0.5.0-alpha", "tag": "v0.5.0-alpha",
				"prerelease": true, "notes": "## 0.5.0-alpha\n- 红果触摸播放器",
				"assets": [
					{"name":"SHA256SUMS","url":"windows-amd64/SHA256SUMS","size":10},
					{"name":"mydouyin-setup-0.5.0-alpha-amd64.exe","url":"windows-amd64/mydouyin-setup-0.5.0-alpha-amd64.exe","size":123},
					{"name":"MyDouyin.exe","url":"windows-amd64/MyDouyin.exe","size":100}
				]
			}`)
		case "/stable/latest.json":
			fmt.Fprint(w, `{"schema":1,"channel":"stable","version":"0.4.5","tag":"v0.4.5","prerelease":false,"assets":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldBase, oldReleases := updateR2Base, updateReleases
	updateR2Base = srv.URL
	updateReleases = srv.URL + "/releases"
	t.Cleanup(func() { updateR2Base, updateReleases = oldBase, oldReleases })

	// An older alpha build sees the newer alpha release.
	rel, err := updateCheckAt(context.Background(), "0.4.9-alpha")
	if err != nil || rel == nil || rel.Version != "0.5.0-alpha" {
		t.Fatalf("alpha check = %+v, %v", rel, err)
	}
	if !strings.Contains(rel.Notes, "红果触摸播放器") {
		t.Fatalf("notes = %q", rel.Notes)
	}
	if len(paths) != 1 || paths[0] != "/alpha/latest.json" {
		t.Fatalf("alpha build asked %v, want only the alpha manifest", paths)
	}
	// The alpha build already on 0.5.0-alpha is up to date from R2.
	rel, err = updateCheckAt(context.Background(), "0.5.0-alpha")
	if err != nil || rel != nil {
		t.Fatalf("same alpha version = %+v, %v; want up to date", rel, err)
	}
	// A stable build reads the stable manifest.
	rel, err = updateCheckAt(context.Background(), "0.4.5")
	if err != nil || rel != nil {
		t.Fatalf("stable check = %+v, %v; want up to date", rel, err)
	}
	if paths[len(paths)-1] != "/stable/latest.json" {
		t.Fatalf("stable build asked %v", paths)
	}
}

// A stable build never takes a prerelease from R2; when R2 fails it falls
// back to GitHub releases, where a stable build skips prereleases too.
func TestUpdateCheckFallsBackToGitHub(t *testing.T) {
	var ghHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stable/latest.json":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		case "/releases":
			ghHits.Add(1)
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"tag_name": "v0.5.0-alpha", "prerelease": true, "assets": []map[string]any{
					{"name": "mydouyin-setup-0.5.0-alpha-amd64.exe", "browser_download_url": "https://github.com/example/alpha-setup.exe", "size": 20},
				}},
				{"tag_name": "v0.4.6", "prerelease": false, "body": "stable notes", "assets": []map[string]any{
					{"name": "mydouyin-setup-0.4.6-amd64.exe", "browser_download_url": "https://github.com/example/setup.exe", "size": 20},
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldBase, oldReleases := updateR2Base, updateReleases
	updateR2Base = srv.URL
	updateReleases = srv.URL + "/releases"
	t.Cleanup(func() { updateR2Base, updateReleases = oldBase, oldReleases })

	rel, err := updateCheckAt(context.Background(), "0.4.5")
	if err != nil || rel == nil || rel.Version != "0.4.6" || rel.Notes != "stable notes" {
		t.Fatalf("stable fallback = %+v, %v", rel, err)
	}
	if ghHits.Load() != 1 {
		t.Fatalf("GitHub asked %d times", ghHits.Load())
	}
	// An alpha build's GitHub fallback accepts a newer prerelease.
	rel, err = githubUpdateCheckAt(context.Background(), "0.4.9-alpha")
	if err != nil || rel == nil || rel.Version != "0.5.0-alpha" {
		t.Fatalf("alpha GitHub fallback = %+v, %v", rel, err)
	}
	// A stable build's GitHub fallback skips the prerelease and takes 0.4.6.
	rel, err = githubUpdateCheckAt(context.Background(), "0.4.5")
	if err != nil || rel == nil || rel.Version != "0.4.6" {
		t.Fatalf("stable GitHub fallback = %+v, %v", rel, err)
	}
}

// A prerelease in the stable channel's manifest is refused (and so falls
// back to GitHub rather than being installed).
func TestStableChannelRefusesPrereleaseManifest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"schema":1,"channel":"stable","version":"0.5.0-alpha","prerelease":true,"assets":[{"name":"mydouyin-setup-0.5.0-alpha-amd64.exe","url":"x.exe"}]}`)
	}))
	defer srv.Close()
	oldBase := updateR2Base
	updateR2Base = srv.URL
	t.Cleanup(func() { updateR2Base = oldBase })
	if rel, err := r2UpdateCheckAt(context.Background(), "0.4.5"); err == nil || rel != nil {
		t.Fatalf("stable channel took prerelease: %+v, %v", rel, err)
	}
}
