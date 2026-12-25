package app

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/yt"
)

// ytShellYoutube is MyYouTube 的触屏外壳适配：沿用原有流解析、字幕、评论、
// 合辑、清晰度与音轨状态，只由触屏外壳绘制画面和控件。
func (a *app) ytPlayerView(c *ui.Context, y *ytApp, p *ytPage) {
	yp := y.player
	if yp == nil {
		return
	}
	_, winW := a.roomSize(c)
	if !yp.drawerOpen {
		a.shell.comments = false
	}
	if a.shell.comments && yp.drawerOpen {
		ui.Row(c.Key("yt-shell-row")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.ytShellStage(c, y, yp)
			a.ytCommentsPanel(c, y, yp, min(420, winW*0.38))
		})
		return
	}
	a.ytShellStage(c, y, yp)
}

func (a *app) ytCommentsPanel(c *ui.Context, y *ytApp, yp *ytPlayer, width float32) {
	a.panelWidth(ui.Column(c.Key("yt-comments-panel")), width).MinHeight(0).Radius(12).Clip().
		Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c.Key("yt-comments-head")).Padding(12, 14, 12, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			title := "评论"
			if yp.comments != nil && yp.comments.total != "" {
				title = "评论 " + yp.comments.total
			}
			ui.Text(c, tl(title)).FontSize(14).FontWeight(700).TextColor(pal.strong).Grow(1).SingleLine()
			if iconButton(c.Key("yt-comments-close"), iconClose, 14, pal.muted, "收起评论").Clicked() {
				yp.drawerOpen = false
				a.shell.comments = false
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		a.ytDrawerComments(c, y, yp)
	})
}

func (a *app) ytShellStage(c *ui.Context, y *ytApp, yp *ytPlayer) {
	radius := float32(10)
	if a.theater {
		radius = 0
	}
	box := ui.Box(c.Key("yt-shell-stage")).Grow(1).MinHeight(240).Radius(radius).Clip().Background(ui.RGB(0, 0, 0))
	if nativePlayer(yp.pl.vp) {
		box.Background(ui.Color{})
	}
	box.Children(func() {
		picture := ui.Box(c.Key("yt-picture")).Absolute().Top(0).Left(0).Right(0).Bottom(0).HandleInput(a.videoInput(a.ytTogglePlay))
		a.touchUpdate(c, a.ytTouchPlayer(yp, picture))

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
		overOverlay := over && !a.clear && yp.hud.overlayHovered
		pinned := yp.paused || yp.dragging || yp.loading || yp.errMsg != "" || overBar || overOverlay ||
			a.shell.anyPanel() || a.shell.sliderDragging || !a.clear && a.shell.descOpen
		engaged := yp.dragging || a.shell.anyPanel() || a.shell.sliderDragging || !a.clear && a.shell.descOpen
		wantControls, hideIn := yp.hud.want(now, px, py, over, pinned, engaged)
		if a.shell.barHidden {
			wantControls, hideIn = false, 0
		}
		a.clearStage = true
		yp.hud.visible = wantControls
		if hideIn > 0 {
			c.After(hideIn)
		}
		alpha := box.AnimateTo("yt-controls-alpha", onOff(wantControls, float32(1), float32(0)), ui.Animation{Duration: 200 * time.Millisecond})
		if !wantControls {
			box.Cursor(ui.CursorNone)
			picture.Cursor(ui.CursorNone)
		}

		picture.Children(func() {
			if yp.pl.vp != nil {
				a.renderStageVideo(c, yp.pl.vp, box, radius)
			}
			if !videoPictureReady(yp.pl.vp) && y != nil && y.img != nil && yp.video.Cover != "" {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGB(0, 0, 0)).PassThrough().Children(func() {
					if bmp := y.img.get(yp.video.Cover); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Contain).PassThrough()
					}
				})
			}
		})

		at := yp.at()
		dur := yp.duration()
		if yp.pl.vp != nil && yp.errMsg == "" {
			if err := yp.pl.vp.Err(); err != nil && !errors.Is(err, io.EOF) {
				if !a.ytRetrySDR(yp, yp.streamItag, at, err) &&
					!a.ytRetryWithoutAV1(yp, yp.streamAV1 && !videoPictureReady(yp.pl.vp), at) {
					yp.errMsg = err.Error()
					yp.releasePlayer()
				}
			}
		}
		a.ytUpdatePlayback(yp, at, dur)
		if yp.pl.vp != nil && !yp.paused {
			c.After(250 * time.Millisecond)
		}

		// 原生字幕或 AI 实时字幕。
		bottomOffset := float32(20)
		if alpha > 0.05 {
			bottomOffset = 74
		}
		hasNative := !a.subtitlesOff && yp.activeSubIdx >= 0 && (yp.subLoading || len(yp.subCues) > 0)
		if !a.syncAndDrawAISubtitle(c, "yt", yp.aiSubSource(), at, yp.paused, hasNative, bottomOffset, bounds.H) {
			if !a.clear && hasNative {
				if cue, ok := ytActiveCue(yp.subCues, at); ok {
					ui.Column(c.Key("yt-sub-overlay")).Absolute().Left(32).Right(32).Bottom(bottomOffset).
						AlignItems(ui.Center).PassThrough().ZIndex(12).Children(func() {
						size := a.subtitleFont(bounds.H)
						ui.Column(c).Padding(size*0.38, size*0.85).Gap(3).Radius(8).AlignItems(ui.Center).
							Background(ui.RGBA(0, 0, 0, 0.72)).PassThrough().Children(func() {
							if cue.Translated != "" && cue.Translated != cue.Text {
								ui.Text(c, tl(cue.Translated)).FontSize(size).FontWeight(600).TextColor(white)
								if yp.subBilingual {
									ui.Text(c, tl(cue.Text)).FontSize(size * 0.78).TextColor(ui.RGBA(255, 255, 255, 0.78))
								}
							} else {
								ui.Text(c, tl(cue.Text)).FontSize(size).FontWeight(500).TextColor(white)
							}
						})
					})
				}
			}
		}

		if yp.seekWait.spinning(c, yp.pl.vp != nil && !yp.paused && !yp.finished, at) {
			seekSpinner(c, "yt-seek-wait")
		}
		yp.pl.logShown("youtube", yp.video.ID, yp.errMsg)
		if yp.loading {
			ui.Column(c.Key("yt-loading")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(8).
				Background(ui.RGBA(0, 0, 0, 0.45)).ZIndex(14).Children(func() {
				if yp.adWait > 0 && yp.adWaitFrom.IsZero() {
					yp.adWaitFrom = now
				}
				left := yp.adWait - now.Sub(yp.adWaitFrom)
				if yp.adWait <= 0 || left <= 0 {
					ui.Text(c, tl(ytFirstNonEmpty(yp.status, "正在载入…"))).FontSize(13.5).FontWeight(500).TextColor(white)
					return
				}
				secs := int(math.Ceil(left.Seconds()))
				c.After(left - time.Duration(secs-1)*time.Second)
				ui.Text(c, tl(fmt.Sprintf("前贴片广告已跳过，YouTube 要求再等 %d 秒才给正片", secs))).FontSize(13.5).FontWeight(500).TextColor(white)
				const trackW = float32(220)
				done := float32(yp.adWait-left) / float32(yp.adWait)
				ui.Box(c.Key("yt-ad-wait")).Width(trackW).Height(4).Radius(2).Clip().Background(ui.RGBA(255, 255, 255, 0.22)).Children(func() {
					ui.Box(c).Width(trackW * min(1, max(0, done))).Height(4).Radius(2).Background(pal.accent)
				})
			})
		} else if yp.errMsg != "" {
			ui.Column(c.Key("yt-err")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(12).PaddingX(24).
				Background(ui.RGBA(0, 0, 0, 0.72)).ZIndex(14).Children(func() {
				ui.Text(c, tl(yp.errMsg)).FontSize(13.5).TextColor(white).MaxLines(4)
				if yp.errHint != "" {
					ui.Text(c, tl(yp.errHint)).FontSize(13.5).TextColor(white).MaxLines(4)
				}
				ui.Row(c).Gap(10).Children(func() {
					if yp.signIn && ui.Button(c.Key("yt-verify"), tl("登录验证")).Clicked() {
						a.ytOpenVerify(yp)
					}
					if ui.Button(c.Key("yt-retry"), tl("重试")).Clicked() {
						a.ytLoadWatchAndPlay(yp, yp.resume)
					}
					if ui.Button(c.Key("yt-open-ext"), tl("在浏览器打开")).Clicked() {
						u := "https://www.youtube.com/watch?v=" + yp.video.ID
						go func() { _ = openExternalBrowser(u) }()
					}
				})
			})
		}

		// 触屏播放器外壳是 YouTube 唯一的播放器界面。
		if a.shellStage(c, a.ytShell(y, yp), bounds.W, bounds.H, alpha, wantControls) {
			yp.hud.overlayHovered = true
		}
		a.boostBadge(c)
		a.stageIndicator(c)
	})
}

func ytCountValue(text string) int {
	s := strings.TrimSpace(strings.ReplaceAll(text, ",", ""))
	if s == "" {
		return 0
	}
	mult := 1.0
	for _, suf := range []struct {
		s string
		m float64
	}{{"万", 10000}, {"亿", 100000000}, {"K", 1e3}, {"M", 1e6}, {"B", 1e9}} {
		if strings.HasSuffix(strings.ToUpper(s), suf.s) {
			mult = suf.m
			s = strings.TrimSpace(strings.TrimSuffix(s, suf.s))
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int(f * mult)
}

func (a *app) ytShell(y *ytApp, yp *ytPlayer) shellData {
	title := ytFirstNonEmpty(yp.detail.Title, yp.video.Title, yp.video.ID)
	author := ytFirstNonEmpty(yp.detail.Author, yp.video.Author)
	desc := strings.TrimSpace(yp.detail.FullDescription)
	if desc == "" {
		desc = strings.TrimSpace(yp.video.Description)
	}
	comments := 0
	if yp.comments != nil {
		comments = ytCountValue(yp.comments.total)
		if comments == 0 {
			comments = len(yp.comments.items)
		}
	}
	link := "https://www.youtube.com/watch?v=" + yp.video.ID
	d := shellData{
		Author:     author,
		Date:       ytFirstNonEmpty(yp.detail.PublishText, yp.video.PublishText),
		Title:      title,
		Desc:       desc,
		Avatar:     ytFirstNonEmpty(yp.detail.AuthorAvatar, yp.video.AuthorAvatar),
		Likes:      ytCountValue(yp.detail.LikesText),
		Comments:   comments,
		Liked:      yp.detail.Liked,
		At:         yp.at(),
		Of:         yp.duration(),
		Live:       yp.isLive(),
		Paused:     yp.paused,
		Muted:      a.muted,
		Volume:     a.volume,
		Speed:      a.speedOf(modeYouTube),
		FullScreen: a.fullScreen(),

		DrawAvatar: func(c *ui.Context, size float32) {
			a.ytAvatar(c, y, ytFirstNonEmpty(yp.detail.AuthorAvatar, yp.video.AuthorAvatar), author, size)
		},
		SeekPreview: func() (float32, bool) {
			if !yp.dragging {
				return 0, false
			}
			return yp.dragAt, true
		},
		OnToggle: a.ytTogglePlay,
		OnSeek: func(at time.Duration, commit bool) {
			if !commit {
				yp.dragging, yp.dragAt = true, ratioOf(at, yp.duration())
				return
			}
			yp.dragging = false
			a.ytSeekRelative(at - yp.at())
			a.indicateSeek(at)
		},
		OnLike: func() { a.ytToggleLike(yp) },
		OnComment: func() {
			if a.shell.comments {
				a.shell.comments, yp.drawerOpen = false, false
				return
			}
			a.shell.closePanels()
			a.shell.comments, yp.drawerOpen = true, true
			if cf := yp.comments; cf != nil && !cf.loaded && !cf.loading && cf.token != "" {
				a.ytLoadComments(yp, true)
			}
		},
		OnShare:    func() { a.biliCopy(link, "已复制视频链接") },
		OnSave:     func() { a.ytAddToWatchLater(yp) },
		OnLater:    func() { a.ytAddToWatchLater(yp) },
		OnCopyLink: func() { a.biliCopy(link, "已复制视频链接") },
		OnAvatar: func() {
			if yp.detail.ChannelID != "" {
				a.ytOpenChannel(yp.detail.ChannelID, author, ytFirstNonEmpty(yp.detail.AuthorAvatar, yp.video.AuthorAvatar))
			}
		},
		OnAuthor: func() {
			if yp.detail.ChannelID != "" {
				a.ytOpenChannel(yp.detail.ChannelID, author, ytFirstNonEmpty(yp.detail.AuthorAvatar, yp.video.AuthorAvatar))
			}
		},
		OnVolume:     func(v float64) { a.setVolume(v, v == 0) },
		OnMute:       func() { a.shellToggleMute() },
		OnFullScreen: func() { a.toggleFullScreen() },
		OnSpeed:      func(v float64) { a.setSpeed(modeYouTube, v) },
		Actions: []shellAction{
			{Label: onOff(yp.detail.Subscribed, "已订阅频道", "订阅频道"), On: yp.detail.Subscribed, OnClick: func() { a.ytToggleSubscribe(yp) }},
			{Label: onOff(a.yt != nil && a.yt.downloading(yp.video.ID), "下载中…", "下载视频"), OnClick: func() { a.ytChooseDownload(yp) }},
			{Label: "在浏览器打开", OnClick: func() {
				go func() { _ = openExternalBrowser(link) }()
			}},
		},
		Debug: func() []shellInfoRow { return a.ytPlaybackInfo(yp) },
	}

	// 清晰度。
	heights := append([]int{0}, yp.heights...)
	d.Qualities = append(d.Qualities, shellChoice{Label: "自动", On: yp.wantHeight == 0})
	for _, h := range yp.heights {
		d.Qualities = append(d.Qualities, shellChoice{Label: yt.QualityLabel(h, 0), On: yp.wantHeight == h})
	}
	d.OnQuality = func(i int) {
		if i >= 0 && i < len(heights) {
			a.ytSetQuality(heights[i])
		}
	}

	// 字幕：关闭、原生字幕与 AI 字幕。
	d.Subtitles = append(d.Subtitles, shellChoice{Label: "关闭字幕", On: yp.activeSubIdx < 0 && !a.aiSub.on})
	for i, tr := range yp.subtitles {
		name := tr.Name
		if name == "" {
			name = tr.Lang
		}
		if tr.Auto {
			name += " (自动)"
		}
		d.Subtitles = append(d.Subtitles, shellChoice{Label: name, On: !a.aiSub.on && yp.activeSubIdx == i})
	}
	d.Subtitles = append(d.Subtitles, shellChoice{Label: "AI 字幕", On: a.aiSub.on})
	aiIdx := len(d.Subtitles) - 1
	key := yp.aiSubKey()
	d.OnSubtitle = func(i int) {
		if i < 0 {
			return
		}
		if i == 0 {
			a.setAISubEnabled(false)
			a.ytSelectSubtitle(yp, -1)
			return
		}
		if i == aiIdx {
			a.setAISubEnabled(true)
			a.ytSelectSubtitle(yp, -1)
			return
		}
		if i-1 < len(yp.subtitles) {
			a.preferNativeSubtitles(key)
			a.ytSelectSubtitle(yp, i-1)
		}
	}

	// 音轨。
	activeID := yp.wantAudioTrackID
	if activeID == "" {
		activeID = yp.curAudioTrackID
	}
	for _, tr := range yp.audioTracks {
		label := ytAudioTrackLabel(tr)
		d.AudioTracks = append(d.AudioTracks, shellChoice{Label: label, On: tr.ID != "" && tr.ID == activeID})
	}
	tracks := yp.audioTracks
	d.OnAudioTrack = func(i int) {
		if i >= 0 && i < len(tracks) {
			a.ytSetAudioTrack(tracks[i].ID)
		}
	}

	// 章节。
	for _, ch := range yp.detail.Chapters {
		d.Chapters = append(d.Chapters, shellChapter{At: time.Duration(ch.StartSec) * time.Second, Title: ch.Title})
	}
	chapters := yp.detail.Chapters
	d.OnChapter = func(i int) {
		if i >= 0 && i < len(chapters) {
			yp.jump(time.Duration(chapters[i].StartSec) * time.Second)
			a.ytCheckpoint()
		}
	}

	// 合辑/播放列表作为外壳选集。
	if items := yp.playlist.Items; len(items) > 1 {
		d.EpisodesName = "合辑 · " + ytFirstNonEmpty(yp.playlist.Title, title)
		d.Current = yp.trackIndex()
		for _, it := range items {
			d.Episodes = append(d.Episodes, shellEpisode{Title: it.Title})
		}
		d.BarEpisodes = true
		d.OnEpisode = func(i int) {
			if i < 0 || i >= len(items) || items[i].ID == yp.video.ID {
				return
			}
			a.ytStartVideo(items[i], 0, yp)
		}
	}
	return d
}

func (a *app) ytPlaybackInfo(yp *ytPlayer) []shellInfoRow {
	if yp == nil {
		return nil
	}
	rows := []shellInfoRow{
		{Label: "视频", Value: yp.video.ID},
		{Label: "清晰度", Value: yt.QualityLabel(yp.curHeight, yp.curFPS)},
		{Label: "播放状态", Value: onOff(yp.paused, "已暂停", "播放中")},
	}
	if yp.status != "" {
		rows = append(rows, shellInfoRow{Label: "状态", Value: yp.status})
	}
	if len(yp.av1Heights) > 0 {
		rows = append(rows, shellInfoRow{Label: "AV1", Value: yt.QualityLabel(yp.av1Heights[0], 0) + " 需要 AV1 硬解：" + ytAV1Requirement()})
	}
	return rows
}
