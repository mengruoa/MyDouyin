package app

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/tvbox"
)

func (a *app) tvPlayerView(c *ui.Context, t *tvApp) {
	if t == nil || t.player == nil {
		return
	}
	a.tvShellStage(c, t, t.player)
}

// tvShellStage 是 MyTV 唯一的播放器舞台：沿用原有流解析、转封装、字幕、
// 音轨、选集、线路与片源状态，画面和控件只由触屏外壳绘制。
func (a *app) tvShellStage(c *ui.Context, t *tvApp, tp *tvPlayer) {
	if tp.pl.vp != nil && !tp.live && !tp.finished && !tp.loading && tp.errMsg == "" {
		if err := tp.pl.vp.Err(); err != nil && !errors.Is(err, io.EOF) {
			pos := tp.currentPos()
			if pos <= 0 {
				pos = max(tp.lastAt, tp.startAt)
			}
			a.tvTryTranscode(tp, pos)
		}
	}
	radius := onOff(a.theater, float32(0), 10)
	box := ui.Box(c.Key("tv-stage")).Grow(1).MinHeight(240).Clip().Radius(radius).Background(ui.RGB(0, 0, 0))
	if nativePlayer(tp.pl.vp) {
		box.Background(ui.Color{})
	}
	box.Children(func() {
		picture := ui.Box(c.Key("tv-picture")).Absolute().Top(0).Left(0).Right(0).Bottom(0).HandleInput(a.videoInput(a.tvTogglePlay))
		a.touchUpdate(c, a.tvTouchPlayer(tp, picture))

		bounds := box.Bounds()
		now := c.Now()
		px, py, over := box.PointerPosition()
		if px != a.shell.lastPx || py != a.shell.lastPy {
			if !a.touch.on {
				a.shell.barHidden = false
			}
			a.shell.lastPx, a.shell.lastPy = px, py
		}
		overBar := over && bounds.H > 0 && py >= bounds.H-72
		overOverlay := over && !a.clear && tp.hud.overlayHovered
		pinned := tp.paused || tp.dragging || tp.loading || tp.detailLoading || tp.errMsg != "" || tp.detailErr != "" ||
			tp.ext == tvExtHanded || overBar || overOverlay || a.shell.anyPanel() ||
			a.shell.sliderDragging || !a.clear && a.shell.descOpen
		engaged := tp.dragging || a.shell.anyPanel() || a.shell.sliderDragging || !a.clear && a.shell.descOpen
		wantControls, hideIn := tp.hud.want(now, px, py, over, pinned, engaged)
		if a.shell.barHidden {
			wantControls, hideIn = false, 0
		}
		a.clearStage = true
		tp.hud.visible = wantControls
		if hideIn > 0 {
			c.After(hideIn)
		}
		alpha := box.AnimateTo("tv-controls-alpha", onOff(wantControls, float32(1), float32(0)), ui.Animation{Duration: 200 * time.Millisecond})
		if !wantControls {
			box.Cursor(ui.CursorNone)
			picture.Cursor(ui.CursorNone)
		}

		picture.Children(func() {
			if tp.pl.vp != nil {
				a.renderStageVideo(c, tp.pl.vp, box, radius)
			}
			if !videoPictureReady(tp.pl.vp) && !tp.live && t.img != nil && tp.vod.CoverURL != "" {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGB(0, 0, 0)).PassThrough().Children(func() {
					if bmp := t.img.get(tp.vod.CoverURL); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Contain).Opacity(0.5).PassThrough()
					}
				})
			}
		})

		at, dur := tp.at(), tp.duration()
		a.tvTick(tp, at, dur)
		if tp.pl.vp != nil && !tp.paused {
			c.After(250 * time.Millisecond)
		}

		subBottom := onOff(wantControls, float32(76), 28)
		hasNative := tp.subLoading || tp.hasSubtitleActive()
		if !a.syncAndDrawAISubtitle(c, "tv", tp.aiSubSource(), at, tp.paused, hasNative, subBottom, bounds.H) {
			a.tvSubtitleOverlay(c, tp, at, subBottom, bounds.H)
		}
		a.tvStageStatus(c, tp)
		a.boostBadge(c)
		a.stageIndicator(c)

		if a.theater && !a.fullScreen() {
			ui.Box(c.Key("tv-theater-drag")).Absolute().Top(0).Left(0).Right(0).Height(theaterDragH).DragWindow()
		}
		if a.shellStage(c, a.tvShell(t, tp), bounds.W, bounds.H, alpha, wantControls) {
			tp.hud.overlayHovered = true
		}
	})
}

func (a *app) tvShell(t *tvApp, tp *tvPlayer) shellData {
	title := tp.title()
	author := strings.TrimSpace(tp.sourceLabel())
	date := ""
	desc := ""
	if tp.live {
		author = tvFirst(tp.channel.Group, "直播")
		date = "直播中"
		desc = fmt.Sprintf("线路 %d/%d", tp.lineIdx+1, max(1, len(tp.channel.URLs)))
	} else {
		ep, _ := tp.episode()
		route, _ := tp.route()
		date = tvJoin(tp.vod.Year, tp.vod.Area)
		desc = tvJoin(ep.Name, route.Flag, tp.vod.Remarks)
	}
	d := shellData{
		Author:       author,
		NoAt:         true,
		Date:         date,
		Title:        title,
		Desc:         desc,
		HideAvatar:   true,
		Saved:        tp.favorite,
		At:           tp.at(),
		Of:           tp.duration(),
		Live:         tp.live,
		LikeReserved: tp.live,
		Paused:       tp.paused,
		Muted:        a.muted,
		Volume:       a.volume,
		Speed:        a.speedOf(modeTVBox),
		FullScreen:   a.fullScreen(),

		OnToggle: func() { a.tvTogglePlay() },
		OnSeek: func(at time.Duration, commit bool) {
			if tp.live {
				return
			}
			if !commit {
				tp.dragging, tp.dragAt = true, ratioOf(at, tp.duration())
				return
			}
			tp.dragging = false
			a.tvSeek(tp, at)
			a.indicateSeek(at)
		},
		OnSave: func() {
			if !tp.live {
				a.tvToggleFavorite(tp)
			}
		},
		OnVolume:     func(v float64) { a.setVolume(v, v == 0) },
		OnMute:       func() { a.shellToggleMute() },
		OnFullScreen: func() { a.toggleFullScreen() },
		OnSpeed:      func(v float64) { a.setSpeed(modeTVBox, v) },
		Debug:        func() []shellInfoRow { return a.tvPlaybackInfo(tp) },
	}

	// 清晰度 / 直播线路。
	labels, cur := tp.streamLabels()
	for i, label := range labels {
		d.Qualities = append(d.Qualities, shellChoice{Label: label, On: i == cur})
	}
	if len(labels) > 0 {
		d.OnQuality = func(i int) {
			if i >= 0 && i < len(labels) {
				a.tvPickStream(tp, i)
			}
		}
	}

	// 音轨（容器内嵌多音轨）。
	if !tp.live && len(tp.audioTracks) >= 2 {
		seen := make(map[string]int, len(tp.audioTracks))
		var tracks []mediaAudioTrack
		for i, tr := range tp.audioTracks {
			label := tvFirst(tr.Label, fmt.Sprintf("音轨 %d", i+1))
			seen[label]++
			if seen[label] > 1 {
				label = fmt.Sprintf("%s (%d)", label, seen[label])
			}
			d.AudioTracks = append(d.AudioTracks, shellChoice{Label: label, On: tr.TrackNum == tp.audioTrackNum})
			tracks = append(tracks, mediaAudioTrack{trackNum: tr.TrackNum})
		}
		d.OnAudioTrack = func(i int) {
			if i >= 0 && i < len(tracks) {
				a.tvSelectAudioTrack(tp, tracks[i].trackNum)
			}
		}
	}

	// 字幕：关闭、AI、内嵌与外挂字幕。
	type subPick struct {
		kind  int // 0 off, 1 ai, 2 embed, 3 external
		idx   int
		track uint64
	}
	var picks []subPick
	subOn := tp.subIdx >= 0 || tp.embedSubNum != 0
	showSubs := !tp.live || a.aiSub.on || subOn || tp.res != nil && (len(tp.res.Subs) > 0 || len(tp.embedSubs) > 0)
	if showSubs {
		d.Subtitles = append(d.Subtitles, shellChoice{Label: "关闭字幕", On: !a.aiSub.on && !subOn})
		picks = append(picks, subPick{kind: 0})
		embedLabels := make(map[string]int, len(tp.embedSubs))
		for i, s := range tp.embedSubs {
			label := tvFirst(s.Label, fmt.Sprintf("字幕 %d", i+1))
			n := embedLabels[label] + 1
			embedLabels[label] = n
			if n > 1 {
				label = fmt.Sprintf("%s (%d)", label, n)
			}
			d.Subtitles = append(d.Subtitles, shellChoice{Label: "内嵌 · " + label, On: !a.aiSub.on && tp.embedSubNum == s.TrackNum})
			picks = append(picks, subPick{kind: 2, track: s.TrackNum})
		}
		var subs []tvbox.SubtitleTrack
		if tp.res != nil {
			subs = tp.res.Subs
		}
		extLabels := make(map[string]int, len(subs))
		for i, s := range subs {
			label := tvSubtitleLabel(s, i)
			n := extLabels[label] + 1
			extLabels[label] = n
			if n > 1 {
				label = fmt.Sprintf("%s (%d)", label, n)
			}
			d.Subtitles = append(d.Subtitles, shellChoice{Label: label, On: !a.aiSub.on && tp.embedSubNum == 0 && i == tp.subIdx})
			picks = append(picks, subPick{kind: 3, idx: i})
		}
		d.Subtitles = append(d.Subtitles, shellChoice{Label: "AI 字幕", On: a.aiSub.on})
		picks = append(picks, subPick{kind: 1})
		key := tp.aiSubKey()
		d.OnSubtitle = func(i int) {
			if i < 0 || i >= len(picks) {
				return
			}
			p := picks[i]
			switch p.kind {
			case 0:
				a.setAISubEnabled(false)
				a.tvLoadSubtitle(tp, -1)
				tp.embedSubNum = 0
				tp.embedSubAuto = true
			case 1:
				a.setAISubEnabled(true)
			case 2:
				a.preferNativeSubtitles(key)
				if tp.embedSubNum != p.track {
					a.tvSelectEmbeddedSubtitle(tp, p.track)
				}
			case 3:
				a.preferNativeSubtitles(key)
				if p.idx != tp.subIdx || tp.embedSubNum != 0 {
					a.tvLoadSubtitle(tp, p.idx)
				}
			}
		}
	}

	// 选集：当前线路的剧集。
	if !tp.live {
		if eps := tp.episodes(); len(eps) > 1 {
			route, _ := tp.route()
			d.EpisodesName = "选集 · " + tvFirst(route.Flag, fmt.Sprintf("全%d集", len(eps)))
			d.Current = tp.epIdx
			d.BarEpisodes = true
			for i, ep := range eps {
				d.Episodes = append(d.Episodes, shellEpisode{Title: tvFirst(ep.Name, fmt.Sprintf("第%d集", i+1))})
			}
			d.OnEpisode = func(i int) {
				if i >= 0 && i < len(eps) && i != tp.epIdx {
					a.tvPlayEpisode(tp.routeIdx, i, 0)
				}
			}
		}
	}

	// ⋯ 菜单：线路、片源、4K 海外源、外部播放与收藏。
	if !tp.live {
		for i, route := range tp.detail.Routes {
			idx := i
			label := "线路 · " + tvFirst(route.Flag, fmt.Sprintf("线路 %d", i+1))
			d.Actions = append(d.Actions, shellAction{Label: label, On: i == tp.routeIdx, OnClick: func() {
				if idx == tp.routeIdx {
					return
				}
				ep := min(max(0, tp.epIdx), max(0, len(route.Episodes)-1))
				a.tvPlayEpisode(idx, ep, 0)
			}})
		}
		for i, v := range tp.altSources {
			if len(tp.altSources) < 2 {
				break
			}
			idx := i
			label := "片源 · " + tvFirst(v.SiteName, v.SiteKey)
			d.Actions = append(d.Actions, shellAction{Label: label, On: i == tp.altIdx, OnClick: func() { a.tvSwitchAltSource(tp, idx) }})
		}
		if t != nil && t.extra() != nil {
			if tp.movy4K {
				d.Actions = append(d.Actions, shellAction{Label: "切回站内源", OnClick: func() { a.tvBackToSiteSource(tp) }})
			} else if !tp.movyLoading {
				d.Actions = append(d.Actions, shellAction{Label: "4K 海外源", OnClick: func() { a.tvSwitchMovy4K(tp) }})
			}
		}
		if t != nil && t.extra() != nil {
			d.Actions = append(d.Actions, shellAction{Label: onOff(tp.onlineSubLoading, "搜索字幕中…", "在线搜索字幕"), On: tp.onlineSubLoading, OnClick: func() { a.tvSearchOnlineSubs(tp) }})
		}
		d.Actions = append(d.Actions, shellAction{Label: a.tvHandoffLabel(), OnClick: func() { a.tvHandoff(tp, false) }})
	} else {
		d.OnReload = func() { a.tvOpenStream(tp, 0) }
	}
	return d
}

type mediaAudioTrack struct{ trackNum uint64 }

func (a *app) tvPlaybackInfo(tp *tvPlayer) []shellInfoRow {
	if tp == nil {
		return nil
	}
	rows := []shellInfoRow{
		{Label: "标题", Value: tp.title()},
		{Label: "来源", Value: tp.sourceLabel()},
		{Label: "状态", Value: tvFirst(tp.status, onOff(tp.paused, "已暂停", "播放中"))},
	}
	if tp.live {
		rows = append(rows, shellInfoRow{Label: "线路", Value: fmt.Sprintf("%d/%d", tp.lineIdx+1, max(1, len(tp.channel.URLs)))})
	} else {
		if ep, ok := tp.episode(); ok {
			rows = append(rows, shellInfoRow{Label: "剧集", Value: ep.Name})
		}
		if labels, cur := tp.streamLabels(); len(labels) > 0 && cur >= 0 && cur < len(labels) {
			rows = append(rows, shellInfoRow{Label: "画质", Value: labels[cur]})
		}
	}
	if tp.res != nil && tp.res.NeedExternalHint != "" {
		rows = append(rows, shellInfoRow{Label: "提示", Value: tp.res.NeedExternalHint})
	}
	return rows
}
