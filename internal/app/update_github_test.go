package app

import "testing"

// A release is newer than the build by its numbers, its -prerelease suffix
// counting below the release it names.
func TestUpdateVersionCompare(t *testing.T) {
	cases := []struct {
		tag, current string
		want         bool
	}{
		{"v0.4.0", "0.3.4", true},
		{"v0.3.4", "0.3.4", false},
		{"0.3.10", "0.3.9", true},
		{"v0.3.9", "0.3.10", false},
		{"v1.0.0", "0.9.9", true},
		{"v0.4.0-beta.1", "0.4.0", false},
		{"v0.4.0", "0.4.0-beta.1", true},
		{"v0.4.0-beta.2", "0.4.0-beta.1", true},
	}
	for _, c := range cases {
		if got := updateVerNewer(c.tag, c.current); got != c.want {
			t.Fatalf("updateVerNewer(%q, %q) = %v, want %v", c.tag, c.current, got, c.want)
		}
	}
}

// The installer a release carries is what installing runs, the portable exe
// where there is none.
func TestUpdateInstallerAsset(t *testing.T) {
	var r ghRelease
	r.Assets = []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	}{
		{Name: "MyDouyin.exe", URL: "https://example/MyDouyin.exe", Size: 10},
		{Name: "mydouyin-setup-0.4.0-amd64.exe", URL: "https://example/setup.exe", Size: 20},
		{Name: "SHA256SUMS", URL: "https://example/sums", Size: 1},
	}
	url, name, size, ok := updateInstallerAsset(r)
	if !ok || url != "https://example/setup.exe" || name != "mydouyin-setup-0.4.0-amd64.exe" || size != 20 {
		t.Fatalf("installer: %q %q %d %v", url, name, size, ok)
	}
	r.Assets = r.Assets[:1]
	if _, name, _, ok := updateInstallerAsset(r); !ok || name != "MyDouyin.exe" {
		t.Fatalf("portable exe: %q %v", name, ok)
	}
	r.Assets = nil
	if _, _, _, ok := updateInstallerAsset(r); ok {
		t.Fatal("no asset picked from none")
	}
}
