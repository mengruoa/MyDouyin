package app

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"douyin/internal/media"
)

// biliAccelFile, in the app's folder, keeps 加速's two switches.
const biliAccelFile = "bili-accel.json"

type biliAccelPrefs struct {
	On      bool `json:"on"`      // 多线程加速
	Mirrors bool `json:"mirrors"` // 大陆 CDN 节点扩展
}

// biliAccel is one player's 加速: its switches, the accelerator of the
// stream playing, and its menu.
type biliAccel struct {
	prefs  biliAccelPrefs
	loaded bool
	handle *media.DASHAccel // nil while off or between streams
}

// loadBiliAccelPrefs reads dir's bili-accel.json: 多线程加速 on and no
// extra nodes where there is none.
func loadBiliAccelPrefs(dir string) biliAccelPrefs {
	p := biliAccelPrefs{On: true}
	if dir == "" {
		return p
	}
	if b, err := os.ReadFile(filepath.Join(dir, biliAccelFile)); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

func (a *app) biliAccelPrefs(bp *biliPlayer) biliAccelPrefs {
	if !bp.accel.loaded {
		bp.accel.prefs, bp.accel.loaded = loadBiliAccelPrefs(a.dir), true
	}
	return bp.accel.prefs
}

func (x *biliAccel) stop() {
	if x.handle != nil {
		x.handle.Close()
		x.handle = nil
	}
}

// biliAccelStart gives bp a new accelerator for the stream about to open,
// on the UI thread, and returns what sets each DASH candidate up with it.
func (a *app) biliAccelStart(bp *biliPlayer) func(*media.DASHSource) {
	bp.accel.stop()
	p := a.biliAccelPrefs(bp)
	if !p.On {
		return func(*media.DASHSource) {}
	}
	h := media.NewDASHAccel(media.DASHAccelConfig{})
	bp.accel.handle = h
	return func(src *media.DASHSource) {
		src.Accel = h
		if p.Mirrors {
			src.Video.URLs = biliMirrorURLs(src.Video.URLs)
			if src.Audio != nil {
				src.Audio.URLs = biliMirrorURLs(src.Audio.URLs)
			}
		}
	}
}

// biliSetAccel saves 加速's switches and opens the video again where it is,
// so they take effect now.

// biliMirrorHosts are B站's own upos mirrors, which serve any
// /upgcxcode/ file under the same signed query. 大陆 CDN 节点扩展 adds them
// after the hosts B站 gave; the accelerator measures each and sets aside
// one that refuses or lags.
var biliMirrorHosts = []string{
	"upos-sz-mirrorcos.bilivideo.com",
	"upos-sz-mirrorali.bilivideo.com",
	"upos-sz-mirrorhw.bilivideo.com",
	"upos-sz-mirror08c.bilivideo.com",
	"upos-sz-estgoss.bilivideo.com",
}

// biliOfficialHost is whether host is B站's own CDN, not a PCDN edge
// (mcdn, szbdyd) on someone's box.
func biliOfficialHost(host string) bool {
	return strings.HasSuffix(host, ".bilivideo.com") && !strings.Contains(host, "mcdn")
}

// biliMirrorURLs is a track's URLs with biliMirrorHosts added: B站's own
// hosts first as given, then the mirrors, then PCDN edges. URLs that are no
// official /upgcxcode/ stream come back as they are.
func biliMirrorURLs(urls []string) []string {
	var official, edge []string
	var tmpl *url.URL
	have := map[string]bool{}
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			edge = append(edge, raw)
			continue
		}
		host := strings.ToLower(u.Hostname())
		have[host] = true
		if !biliOfficialHost(host) {
			edge = append(edge, raw)
			continue
		}
		official = append(official, raw)
		if tmpl == nil && strings.Contains(u.Path, "/upgcxcode/") {
			tmpl = u
		}
	}
	if tmpl == nil {
		return urls
	}
	out := official
	for _, h := range biliMirrorHosts {
		if !have[h] {
			m := *tmpl
			m.Host = h
			out = append(out, m.String())
		}
	}
	return append(out, edge...)
}
