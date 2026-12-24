package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// douyinShell is the touch player shell's data for a 抖音 video (shell.go): the
// mode as it is, drawn by the shell instead of by caption, rail and bar.
func (a *app) douyinShell(p *page, s *slot) shellData {
	if galleryPost(s.v) {
		return a.douyinAlbumShell(p, s)
	}
	d := shellData{
		Author:     s.v.Author,
		Date:       ago(s.v.Created, time.Now()),
		Desc:       s.v.Desc,
		Avatar:     s.v.Avatar,
		Likes:      s.v.Likes,
		Comments:   s.v.Comments,
		Shares:     s.v.Shares,
		Saves:      s.v.Collects,
		Liked:      s.v.Liked,
		Saved:      s.v.Saved,
		Live:       s.v.Live != nil,
		Paused:     a.paused,
		DanmakuOn:  !a.dmOff,
		HasDanmaku: true,
		Later:      a.later[s.v.ID],
		Muted:      a.muted,
		Volume:     a.volume,
		Speed:      a.playSpeed(),
		FullScreen: a.fullScreen(),

		DanmakuText:         &a.dmText,
		DanmakuBox:          &a.dmBox,
		DanmakuSettingsOpen: &a.dmSettingsOpen,
		DanmakuPick:         func() (dmPicked, bool) { return s.dm.pickedInfo(a, 0) },
		OnDanmakuDismiss:    s.dm.unpick,

		// The author's picture from the feed's own cache, and the caption as
		// Douyin writes it: its #话题 a search away, its @某人 their page's.
		DrawAvatar: func(c *ui.Context, size float32) {
			a.avatar(c, vid, s.v.Avatar, s.v.Author, size)
		},
		Caption: func(c *ui.Context, key string, lines int, hovered *bool) ui.Element {
			return a.descTextAt(c, key, p, s, s.v.Desc, 13.5, lines, ui.RGBA(255, 255, 255, 0.88), white, hovered)
		},
		SeekPreview: func() (float32, bool) {
			if !a.dragging {
				return 0, false
			}
			return a.dragAt, true
		},

		OnToggle: a.toggle,
		OnSeek: func(at time.Duration, commit bool) {
			if !commit {
				a.dragging, a.dragAt = true, ratioOf(at, slotDuration(s))
				return
			}
			a.dragging = false
			a.seek(s, at)
		},
		OnLike:    func() { a.like(s) },
		OnComment: func() { a.toggleVideoSheet(s, sheetTabComments) },
		OnShare: func() {
			a.shareOpen = true
			a.openShare(s.v)
		},
		OnSave:   func() { a.collect(s) },
		OnAvatar: func() { a.toggleVideoSheet(s, sheetTabAuthor) },
		OnAuthor: func() { a.openAuthorHandle(p, s.v.Author, s.v.AuthorID, s.v.AuthorHandle) },
		OnLater:  func() { a.toggleLater(s.v) },
		OnCopyLink: func() {
			a.copyLink(s.v)
		},
		OnVolume: func(v float64) { a.setVolume(v, v == 0) },
		OnMute: func() {
			if silent := a.muted || a.volume == 0; silent {
				v := a.volume
				if v == 0 {
					v = 0.5
				}
				a.setVolume(v, false)
			} else {
				a.setVolume(a.volume, true)
			}
		},
		OnFullScreen: func() { a.toggleFullScreen() },
		OnDanmaku: func() {
			a.dmOff = !a.dmOff
			if a.dmOff {
				s.clearDanmaku() // off: what flies goes, and loads again when on
			}
		},
		OnDanmakuSend: func() { a.sendBullet(s) },
		OnSpeed:       func(v float64) { a.setSpeed(a.mode, v) },
		Debug:         func() []shellInfoRow { return a.douyinPlaybackInfo(s) },
	}
	if s.v.Live != nil {
		// 抖音直播 in the touch shell: the anchor and the room's introduction
		// above the bar; 复位 reopens the stream; the audience count stays on
		// the bar; the danmaku field writes into the live chat; 点赞 keeps its
		// place on the rail though live likes are not implemented yet.
		d.Date = "直播中"
		d.LikeReserved = true
		d.OnLike = nil
		if v := strings.TrimSpace(s.v.Live.Viewers); v != "" {
			d.LiveViewers = v + " 人在看"
		} else {
			d.LiveViewers = "直播中"
		}
		d.OnReload = func() {
			a.post(func() {
				s.liveFreshAt, s.liveFrom = time.Time{}, 0
				a.release(s)
				a.prepare(s)
			})
		}
		d.OnAvatar = func() { a.openAuthorHandle(p, s.v.Author, s.v.AuthorID, s.v.AuthorHandle) }
		if chat := a.liveChat; chat != nil {
			d.DanmakuText, d.DanmakuBox = &chat.draft, &chat.shellInput
			d.OnDanmakuSend = func() { a.sendLiveComment(chat) }
			d.OnComment = func() {
				chat.hidden = !chat.hidden
				if !chat.hidden {
					a.clear = false
				}
			}
		} else {
			d.DanmakuText, d.DanmakuBox = nil, nil
			d.OnDanmakuSend = nil
			d.OnComment = nil
		}
		// 分辨率: 智能 or the live definitions Douyin gave, the one in use marked.
		cur := a.liveQuality
		if cur == "" {
			cur = "智能"
		}
		shown := cur
		if cur != "智能" && len(s.v.Qualities) > 0 {
			found := false
			for _, q := range s.v.Qualities {
				if q.Name == cur {
					found = true
					break
				}
			}
			if !found {
				shown = "智能"
			}
		}
		names := []string{"智能"}
		for _, q := range s.v.Qualities {
			if q.Name != "" && q.Name != "智能" {
				names = append(names, q.Name)
			}
		}
		for _, n := range names {
			d.Qualities = append(d.Qualities, shellChoice{Label: n, On: n == shown})
		}
		d.OnQuality = func(i int) {
			if i < 0 || i >= len(names) {
				return
			}
			n := names[i]
			if n != shown || n != cur {
				a.setLiveQuality(n)
				a.toast = "清晰度：" + n
			}
		}
		// 字幕: 关闭 or AI 字幕.
		aiOn := a.aiSub.on
		d.Subtitles = []shellChoice{{Label: "关闭字幕", On: !aiOn}, {Label: "AI 字幕", On: aiOn}}
		d.OnSubtitle = func(i int) { a.setAISubEnabled(i == 1) }
		return d
	}
	d.At = s.at()
	d.Of = slotDuration(s)
	// 分辨率: 智能, then the definitions Douyin gave, the one playing marked.
	shown := videoQuality(s.v, a.quality).Name
	if shown == "" {
		shown = "智能"
	}
	d.Qualities = append(d.Qualities, shellChoice{Label: "智能", On: shown == "智能"})
	seenQuality := map[string]bool{"智能": true}
	for _, q := range s.v.Qualities {
		if q.Name == "" || seenQuality[q.Name] {
			continue
		}
		seenQuality[q.Name] = true
		d.Qualities = append(d.Qualities, shellChoice{Label: q.Name})
	}
	for i := range d.Qualities {
		d.Qualities[i].On = d.Qualities[i].Label == shown
	}
	names := make([]string, len(d.Qualities))
	for i, q := range d.Qualities {
		names[i] = q.Label
	}
	d.OnQuality = func(i int) {
		if i < 0 || i >= len(names) {
			return
		}
		a.setQuality(names[i])
		a.toast = "清晰度：" + names[i]
	}
	// 字幕: 关闭, the video's own track where it has one, and AI subtitles.
	hasSubs := len(s.v.Subtitles) > 0
	aiOn := a.aiSub.on
	d.Subtitles = append(d.Subtitles, shellChoice{Label: "关闭字幕", On: !aiOn && (!hasSubs || a.subtitlesOff)})
	if hasSubs {
		d.Subtitles = append(d.Subtitles, shellChoice{Label: "中文字幕", On: !aiOn && !a.subtitlesOff})
	}
	d.Subtitles = append(d.Subtitles, shellChoice{Label: "AI 字幕", On: aiOn})
	d.OnSubtitle = func(i int) {
		key := a.slotAISubKey(s)
		switch {
		case i == 0:
			a.preferNativeSubtitles(key)
			if hasSubs {
				a.subtitlesOff = true
			}
		case hasSubs && i == 1:
			a.preferNativeSubtitles(key)
			a.subtitlesOff = false
			a.ensureSubtitle(s)
		default:
			a.setAISubEnabled(!aiOn)
		}
	}
	// 章节, as Douyin marks them.
	for _, ch := range s.v.Chapters {
		d.Chapters = append(d.Chapters, shellChapter{At: ch.At, Title: ch.Title})
	}
	d.OnChapter = func(i int) {
		if i >= 0 && i < len(d.Chapters) {
			a.seek(s, d.Chapters[i].At)
		}
	}
	// 合集, as Douyin's sheet lists it.
	if m := s.v.Mix; m.ID != "" {
		name := "合集 · " + m.Name
		if m.Episode > 0 {
			name += fmt.Sprintf(" · 第%d集", m.Episode)
		}
		d.EpisodesName = name
		d.OnEpisodes = func() { a.toggleVideoSheet(s, sheetTabMix) }
	}
	return d
}

// douyinAlbumShell is the touch player's data for a 抖音 图文 post: the same
// caption and rail as a video, each picture lasting five seconds, and the
// slideshow's discrete bars with the picture's number in place of a video's
// clock. Its bar has the play button, the number and the bars at the left,
// and only the volume and full-screen buttons at the right; danmaku,
// definition, subtitles, chapters, speed and 稍后再看 are a video's.
func (a *app) douyinAlbumShell(p *page, s *slot) shellData {
	_, index := s.photoAt()
	desc, fullLabel := s.v.Desc, "完整内容"
	article := s.v.IsArticle()
	if s.v.IsArticle() {
		desc, fullLabel = a.articleIntro(s), "展开全文"
	}
	return shellData{
		Author:        s.v.Author,
		Date:          ago(s.v.Created, time.Now()),
		Desc:          desc,
		Avatar:        s.v.Avatar,
		Likes:         s.v.Likes,
		Comments:      s.v.Comments,
		Shares:        s.v.Shares,
		Saves:         s.v.Collects,
		Liked:         s.v.Liked,
		Saved:         s.v.Saved,
		Album:         true,
		AlbumIndex:    index,
		AlbumTotal:    len(s.photos()),
		AlbumProgress: func(c *ui.Context) { a.albumProgressBars(c, s, true) },
		Paused:        a.paused,
		Muted:         a.muted,
		Volume:        a.volume,
		FullScreen:    a.fullScreen(),

		// The author's picture from the feed's own cache, and the caption as
		// Douyin writes it: its #话题 a search away, its @某人 their page's.
		DrawAvatar: func(c *ui.Context, size float32) {
			a.avatar(c, vid, s.v.Avatar, s.v.Author, size)
		},
		Caption: func(c *ui.Context, key string, lines int, hovered *bool) ui.Element {
			return a.descTextAt(c, key, p, s, desc, 13.5, lines, ui.RGBA(255, 255, 255, 0.88), white, hovered)
		},
		// A 图文 post's caption can outgrow even the unfolded lines: the
		// circled ellipsis beside 展开/收起 opens all of it in a centred
		// window. Ordinary videos keep their own caption without it.
		OnDescFull: func() {
			if s.v.IsArticle() {
				a.openArticle(s.v)
				return
			}
			a.albumDescOpen, a.albumDescSlot = true, s
		},
		DescFullLabel:  fullLabel,
		DescFullAlways: article,

		OnToggle:  a.toggle,
		OnLike:    func() { a.like(s) },
		OnComment: func() { a.toggleVideoSheet(s, sheetTabComments) },
		OnShare: func() {
			a.shareOpen = true
			a.openShare(s.v)
		},
		OnSave:   func() { a.collect(s) },
		OnAvatar: func() { a.toggleVideoSheet(s, sheetTabAuthor) },
		OnAuthor: func() { a.openAuthorHandle(p, s.v.Author, s.v.AuthorID, s.v.AuthorHandle) },
		OnCopyLink: func() {
			a.copyLink(s.v)
		},
		OnVolume: func(v float64) { a.setVolume(v, v == 0) },
		OnMute: func() {
			if silent := a.muted || a.volume == 0; silent {
				v := a.volume
				if v == 0 {
					v = 0.5
				}
				a.setVolume(v, false)
			} else {
				a.setVolume(a.volume, true)
			}
		},
		OnFullScreen: func() { a.toggleFullScreen() },
	}
}

// ratioOf is frac of of, 0 where of is none.
func ratioOf(at, of time.Duration) float32 {
	if of <= 0 {
		return 0
	}
	return float32(max(0, min(at, of))) / float32(of)
}

// shellTextOf trims a text the shell writes, leaving "" for what has nothing.
func shellTextOf(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "\n")
}
