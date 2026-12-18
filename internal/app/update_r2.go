package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Update channels: a stable build (a version without a prerelease suffix)
// updates from the stable channel only; an alpha build (0.5.0-alpha, …)
// updates from the alpha channel, which may carry prereleases. Each channel
// lives in its own directory on the R2 object storage, which is asked first;
// GitHub releases are the fallback when R2 cannot be read.
const (
	updateChannelAlpha  = "alpha"
	updateChannelStable = "stable"
)

// updateR2Base is the public root of the MyDouyin bucket on R2. The channel
// directory holds latest.json, the notes and changelog, and windows-amd64/
// with the installer, portable exe and SHA256SUMS.
var updateR2Base = "https://r2.qqframe.cn/mydouyin"

type r2ReleaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"`
}

type r2ReleaseManifest struct {
	Schema       int              `json:"schema"`
	Channel      string           `json:"channel"`
	Version      string           `json:"version"`
	Tag          string           `json:"tag"`
	Name         string           `json:"name,omitempty"`
	Prerelease   bool             `json:"prerelease"`
	PublishedAt  string           `json:"published_at,omitempty"`
	Notes        string           `json:"notes,omitempty"`
	NotesURL     string           `json:"notes_url,omitempty"`
	ChangelogURL string           `json:"changelog_url,omitempty"`
	Assets       []r2ReleaseAsset `json:"assets"`
}

// updateChannelFor tells which update channel a version belongs to: a
// prerelease suffix (alpha, beta, rc…) is 内测, no suffix is 正式版.
func updateChannelFor(current string) string {
	_, pre := splitUpdateVersion(current)
	if pre != "" {
		return updateChannelAlpha
	}
	return updateChannelStable
}

// updateCheck is the app's update check: the R2 manifest of this build's
// channel first, GitHub releases when that cannot be read.
func (a *app) updateCheck(ctx context.Context) (*release, error) {
	return updateCheckAt(ctx, appVersion())
}

func updateCheckAt(ctx context.Context, current string) (*release, error) {
	r, r2Err := r2UpdateCheckAt(ctx, current)
	if r2Err == nil {
		return r, nil
	}
	r, ghErr := githubUpdateCheckAt(ctx, current)
	if ghErr == nil {
		return r, nil
	}
	return nil, fmt.Errorf("R2: %v；GitHub: %w", r2Err, ghErr)
}

func r2ManifestURL(channel string) string {
	return strings.TrimRight(updateR2Base, "/") + "/" + channel + "/latest.json?t=" + strconv.FormatInt(time.Now().UnixMilli(), 10)
}

func fetchR2Manifest(ctx context.Context, channel string) (*r2ReleaseManifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r2ManifestURL(channel), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "MyDouyin")
	resp, err := updateClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("R2 返回 %s", resp.Status)
	}
	var m r2ReleaseManifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&m); err != nil {
		return nil, fmt.Errorf("R2 更新清单格式错误: %w", err)
	}
	return &m, nil
}

func fetchR2Text(ctx context.Context, rawURL string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "MyDouyin")
	resp, err := updateClient().Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(body))
}

// r2AssetURL resolves an asset URL: absolute when the manifest gives one,
// root-relative against the R2 origin, otherwise relative to the channel.
func r2AssetURL(channel, raw string) string {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "https://"), strings.HasPrefix(raw, "http://"):
		return raw
	case strings.HasPrefix(raw, "/"):
		return strings.TrimRight(updateR2Base, "/") + raw
	case raw == "":
		return ""
	default:
		return strings.TrimRight(updateR2Base, "/") + "/" + channel + "/" + raw
	}
}

func updateR2InstallerAsset(m *r2ReleaseManifest) (r2ReleaseAsset, bool) {
	// Same preference as GitHub releases: the Windows installer, then the
	// portable exe.
	for _, want := range []string{"setup-", "MyDouyin.exe"} {
		for _, a := range m.Assets {
			if a.Name == "" || a.URL == "" || !strings.Contains(a.Name, want) {
				continue
			}
			if want == "setup-" && !strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
				continue
			}
			a.URL = r2AssetURL(m.Channel, a.URL)
			if a.URL == "" {
				continue
			}
			return a, true
		}
	}
	return r2ReleaseAsset{}, false
}

func r2UpdateCheckAt(ctx context.Context, current string) (*release, error) {
	channel := updateChannelFor(current)
	m, err := fetchR2Manifest(ctx, channel)
	if err != nil {
		return nil, err
	}
	if m.Channel != "" && m.Channel != channel {
		return nil, fmt.Errorf("R2 更新通道不符：%s ≠ %s", m.Channel, channel)
	}
	version := strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
	if version == "" {
		return nil, errors.New("R2 更新清单缺少版本号")
	}
	_, pre := splitUpdateVersion(version)
	if channel == updateChannelStable && (m.Prerelease || pre != "") {
		return nil, errors.New("正式版通道收到了预发布版本")
	}
	tag := cmp.Or(strings.TrimSpace(m.Tag), "v"+version)
	if !updateVerNewer(version, current) {
		return nil, nil
	}
	asset, ok := updateR2InstallerAsset(m)
	if !ok {
		return nil, errors.New("这个版本没有 Windows 安装包")
	}
	notes := strings.TrimSpace(m.Notes)
	if notes == "" && m.NotesURL != "" {
		notes = fetchR2Text(ctx, m.NotesURL)
	}
	return &release{
		Version: version,
		Notes:   notes,
		install: func(ctx context.Context, progress func(done, total int64)) error {
			// R2's copy first; GitHub's asset of the same release if it fails.
			r2Err := runUpdateInstaller(ctx, asset.URL, asset.Name, asset.Size, progress)
			if r2Err == nil {
				return nil
			}
			ghURL := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", updateRepo, tag, asset.Name)
			if ghErr := runUpdateInstaller(ctx, ghURL, asset.Name, asset.Size, progress); ghErr == nil {
				return nil
			}
			return r2Err
		},
	}, nil
}
