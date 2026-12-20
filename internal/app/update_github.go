package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	mygonetproxy "github.com/egoist/mygo/netproxy"

	"douyin/internal/netproxy"
)

// This build updates itself from its own repository's GitHub releases, not
// from the upstream app's signed feed, whose key only upstream holds: a
// release carries the Windows installer (and the portable exe), the newest
// non-draft, non-prerelease one newer than this build is offered, and
// installing downloads its installer and runs it silently, as the installer
// quits the app to replace it (see nsisCloseApp in mygo).
const (
	// updateRepo is the repository this build's versions come from.
	updateRepo = "mengruoa/MyDouyin"
)

// updateReleases lists them, newest first. A variable so tests can point it
// at a local server.
var updateReleases = "https://api.github.com/repos/" + updateRepo + "/releases?per_page=10"

// ghRelease is what the GitHub API says of one release.
type ghRelease struct {
	Tag        string `json:"tag_name"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// updateClient is what a check and a download go through: the app's proxy, as
// every request of its own goes, and GitHub's mirrors where they answer.
func updateClient() *http.Client {
	return &http.Client{Transport: netproxy.WithReleaseMirror(mygonetproxy.Transport().Clone())}
}

// githubUpdateCheck asks this build's repository for a version newer than the
// one running, and returns it with what installing it does.
func (a *app) githubUpdateCheck(ctx context.Context) (*release, error) {
	return githubUpdateCheckAt(ctx, appVersion())
}

// githubUpdateCheckAt is githubUpdateCheck for a build whose version is
// current, which a test names.
func githubUpdateCheckAt(ctx context.Context, current string) (*release, error) {
	if updateRepo == "" {
		return nil, errors.New("没有配置更新仓库")
	}
	current = strings.TrimPrefix(current, "v")
	rels, apiErr := fetchReleases(ctx)
	if apiErr != nil {
		// The API's quota is shared by the address, and a release is a
		// redirect there too: the latest tag, and the asset it names by the
		// name every build of it has.
		tag, err := latestReleaseTag(ctx)
		if err != nil {
			return nil, apiErr
		}
		if !updateVerNewer(tag, current) {
			return nil, nil
		}
		version := strings.TrimPrefix(tag, "v")
		name := fmt.Sprintf("mydouyin-setup-%s-amd64.exe", version)
		url := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", updateRepo, tag, name)
		return &release{
			Version: version,
			install: func(ctx context.Context, progress func(done, total int64)) error {
				return runUpdateInstaller(ctx, url, name, 0, progress)
			},
		}, nil
	}
	var best *ghRelease
	// 内测版 (a prerelease suffix on the running version) may take GitHub's
	// prereleases too, so the GitHub fallback offers what the alpha channel
	// on R2 offers; a stable build still skips every prerelease.
	allowPrerelease := updateChannelFor(current) == updateChannelAlpha
	for i := range rels {
		r := &rels[i]
		if r.Draft || (r.Prerelease && !allowPrerelease) || r.Tag == "" {
			continue
		}
		if !updateVerNewer(r.Tag, current) {
			continue
		}
		if best == nil || updateVerNewer(r.Tag, best.Tag) {
			best = r
		}
	}
	if best == nil {
		return nil, nil
	}
	url, name, size, ok := updateInstallerAsset(*best)
	if !ok {
		return nil, errors.New("这个版本没有 Windows 安装包")
	}
	version := strings.TrimPrefix(best.Tag, "v")
	return &release{
		Version: version,
		Notes:   strings.TrimSpace(best.Body),
		install: func(ctx context.Context, progress func(done, total int64)) error {
			return runUpdateInstaller(ctx, url, name, size, progress)
		},
	}, nil
}

// latestReleaseTag is the tag of the repository's latest release, from the
// redirect GitHub answers without the API's quota.
func latestReleaseTag(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://github.com/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "MyDouyin")
	client := updateClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	if loc == "" {
		return "", fmt.Errorf("没有找到最新版本（%s）", resp.Status)
	}
	// https://github.com/<repo>/releases/tag/v0.4.0
	tag := strings.TrimSpace(loc)
	if i := strings.LastIndex(tag, "/"); i >= 0 {
		tag = tag[i+1:]
	}
	if tag == "" {
		return "", errors.New("没有找到最新版本")
	}
	return tag, nil
}

// fetchReleases lists the repository's releases.
func fetchReleases(ctx context.Context) ([]ghRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updateReleases, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MyDouyin")
	resp, err := updateClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	var rels []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rels); err != nil {
		return nil, err
	}
	return rels, nil
}

// updateInstallerAsset picks the Windows installer a release carries, and the
// portable exe when it has no installer.
func updateInstallerAsset(r ghRelease) (url, name string, size int64, ok bool) {
	for _, want := range []string{"setup-", "MyDouyin.exe"} {
		for _, a := range r.Assets {
			if !strings.Contains(a.Name, want) || a.URL == "" {
				continue
			}
			if want == "setup-" && !strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
				continue
			}
			return a.URL, a.Name, a.Size, true
		}
	}
	return "", "", 0, false
}

// errUpdateInstallerRelaunches says the downloaded installer now owns the
// hand-off: it closes this app, replaces its files, and opens the new build
// itself. The app must quit without calling Relaunch: starting the executable
// while the installer is still copying would open the old or a half-replaced
// build, which the installer's CloseApp then closes, leaving nothing running.
var errUpdateInstallerRelaunches = errors.New("update installer relaunches the app")

// runUpdateInstaller downloads the installer and runs it silently, as an
// update does: it quits this app, replaces its files, and opens the new
// version once the files are in place.
func runUpdateInstaller(ctx context.Context, url, name string, size int64, progress func(done, total int64)) error {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "MyDouyin", "updates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, filepath.Base(name))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MyDouyin")
	resp, err := updateClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载返回 %s", resp.Status)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = size
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	// /S: silent, as mygo's installer reads an update: no pages, and it quits
	// this app before it replaces its files. Our installer hook
	// (scripts/installer.nsh) closes any early copy an older build may have
	// started and opens the newly installed build at the end of a silent
	// install.
	cmd := exec.Command(path, "/S")
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return errUpdateInstallerRelaunches
}

// updateVerNewer reports whether tag names a version above current, both as
// "1.2.3" with an optional leading v and a -prerelease suffix, which counts
// below the release it names.
func updateVerNewer(tag, current string) bool {
	return compareUpdateVersion(tag, current) > 0
}

// compareUpdateVersion is -1, 0 or 1 as a is below, equal to or above b.
func compareUpdateVersion(a, b string) int {
	pa, prea := splitUpdateVersion(a)
	pb, preb := splitUpdateVersion(b)
	for i := 0; i < max(len(pa), len(pb)); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case prea == preb:
		return 0
	case prea == "":
		return 1
	case preb == "":
		return -1
	case prea < preb:
		return -1
	}
	return 1
}

// splitUpdateVersion reads "v1.2.3-beta.1" as its numbers and its suffix.
func splitUpdateVersion(v string) ([]int, string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		nums, pre := v[:i], v[i+1:]
		return parseUpdateNumbers(nums), pre
	}
	return parseUpdateNumbers(v), ""
}

func parseUpdateNumbers(v string) []int {
	var out []int
	for _, part := range strings.Split(v, ".") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}
