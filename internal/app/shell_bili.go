package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"douyin/internal/bili"

	"github.com/egoist/mygo/ui"
)

// biliShell is the touch player shell's data for a B站 video (shell.go): the
// layout is Douyin's — full screen picture, the caption at the foot left with
// the title between @UP 主 and the video's introduction, its tags written as
// #话题, 合集 as Douyin lists one, the comments at the right — and 投币, with
// its count, is one of ⋯'s rows.
func (a *app) biliShell(bp *biliPlayer) shellData {
	// 简介: the video's introduction, its tags written as Douyin writes 话题.
	intro := strings.TrimSpace(bp.video.Desc)
	if intro == "" && bp.detail.Desc != "" {
		intro = strings.TrimSpace(bp.detail.Desc)
	}
	rating := ""
	if bp.pgc != nil {
		if score := strings.TrimSpace(bp.pgc.Score); score != "" && score != "0" && score != "0.0" {
			rating = "评分 " + score
		}
	}
	desc := shellTextOf(rating, intro, shellTopics(bp.detail.Tags))
	d := shellData{
		Author:     bp.video.Owner.Name,
		Date:       biliShellDate(bp),
		Title:      bp.video.Title,
		Desc:       desc,
		Avatar:     bp.video.Owner.Avatar,
		Likes:      int(bp.video.Stat.Like),
		Comments:   int(bp.video.Stat.Reply),
		Shares:     int(bp.video.Stat.Share),
		Saves:      int(bp.video.Stat.Favorite),
		Liked:      bp.rel.Liked,
		Saved:      bp.rel.Favorited,
		Paused:     bp.paused,
		DanmakuOn:  !a.dmOff,
		HasDanmaku: true,
		Later:      bp.laterIn,
		Muted:      a.muted,
		Volume:     a.volume,
		Speed:      a.playSpeed(),
		FullScreen: a.fullScreen(),
		Coins:      int(bp.video.Stat.Coin),
		At:         bp.at(),
		Of:         bp.duration(),

		DanmakuText:         &bp.dmDraft,
		DanmakuBox:          &bp.dmInputBox,
		DanmakuSettingsOpen: &bp.dmSettingsOpen,
		DanmakuPick:         func() (dmPicked, bool) { return bp.dm.pickedInfo(a, bp.dmBandTop) },
		OnDanmakuDismiss:    bp.dm.unpick,

		CoverGet: func(u string) *ui.Bitmap {
			if b := a.bili; b != nil && b.img != nil && u != "" {
				return b.img.getSized(bili.ResizeImageURL(u, 960, 540), avatarEdge)
			}
			return nil
		},

		// B站's pictures come with its own requests' headers: the avatar and
		// the works' covers load through its cache, not Douyin's.
		DrawAvatar: func(c *ui.Context, size float32) {
			a.biliAvatar(c, a.bili, bp.video.Owner.Avatar, bp.video.Owner.Name, size)
		},
		Caption: func(c *ui.Context, key string, lines int, hovered *bool) ui.Element {
			return a.biliShellCaption(c, key, desc, lines, hovered)
		},
		// 完整简介: the caption over the picture has room for a few lines; the
		// circled ellipsis beside 展开 opens all of it in a window.
		OnDescFull: func() { bp.descDialogOpen = true },
		Panels:     func(c *ui.Context) { a.biliShellWorksPanel(c) },
		SeekPreview: func() (float32, bool) {
			if !bp.dragging {
				return 0, false
			}
			return bp.dragAt, true
		},

		OnToggle: func() { a.biliTogglePlay() },
		OnSeek: func(at time.Duration, commit bool) {
			if !commit {
				bp.dragging, bp.dragAt = true, ratioOf(at, bp.duration())
				return
			}
			bp.dragging = false
			a.biliSeek(bp, at)
		},
		OnLike: func() { a.biliToggleLike(bp) },
		OnComment: func() {
			if a.shell.comments { // a second tap puts them away, as Douyin's
				a.shell.comments, bp.drawerOpen = false, false
				return
			}
			a.shell.comments, bp.drawerOpen, bp.drawerTab = true, true, biliDrawerTabComments
		},
		OnShare: func() { a.biliCopy("https://www.bilibili.com/video/"+bp.video.BVID, "已复制视频链接") },
		OnSave:  func() { a.biliOpenFavDialog(bp) },
		OnCoin:  func() { a.biliCoinVideo(bp, 2) },
		OnCopyLink: func() {
			a.biliCopy("https://www.bilibili.com/video/"+bp.video.BVID, "已复制视频链接")
		},
		OnAvatar: func() { a.biliShellWorksOpen(bp) },
		OnAuthor: func() {
			a.biliOpenSpace(bp.video.Owner.MID, bp.video.Owner.Name, bp.video.Owner.Avatar)
		},
		OnLater: func() {
			if bp.laterIn {
				a.biliRemoveWatchLater(bp.video.AID)
				bp.laterIn = false
				return
			}
			a.biliAddWatchLater(bp.video.BVID)
			bp.laterIn = true
		},
		OnVolume:     func(v float64) { a.setVolume(v, v == 0) },
		OnMute:       func() { a.shellToggleMute() },
		OnFullScreen: func() { a.toggleFullScreen() },
		OnDanmaku: func() {
			a.dmOff = !a.dmOff
			a.biliEnsureDanmaku(bp)
		},
		OnDanmakuSend: func() { a.biliSendDanmaku(bp) },
		OnSpeed:       func(v float64) { a.setSpeed(a.mode, v) },
	}

	// 分辨率: B站's definitions, the one playing marked.
	var qualityOptions []bili.QualityOption
	for _, q := range bp.pb.AcceptQualities {
		if q.Label == "" {
			continue
		}
		qualityOptions = append(qualityOptions, q)
		d.Qualities = append(d.Qualities, shellChoice{
			Label: q.Label,
			On:    q.QN == bp.pb.Quality,
			VIP:   q.RequiresVIP || q.NeedVIP || strings.Contains(q.Label, "大会员"),
		})
	}
	d.OnQuality = func(i int) {
		if i < 0 || i >= len(qualityOptions) {
			return
		}
		a.biliPickQualityFor(bp, qualityOptions[i])
	}

	// 字幕: 关闭, then the tracks B站 gave.
	if len(bp.subtitles) > 0 {
		d.Subtitles = append(d.Subtitles, shellChoice{Label: "关闭字幕", On: bp.activeSubIdx < 0})
		for i, t := range bp.subtitles {
			name := t.Label
			if name == "" {
				name = t.Lang
			}
			d.Subtitles = append(d.Subtitles, shellChoice{Label: name, On: i == bp.activeSubIdx})
		}
		d.OnSubtitle = func(i int) {
			if i == 0 {
				a.biliSelectSubtitle(bp, -1)
				return
			}
			a.biliSelectSubtitle(bp, i-1)
		}
	}

	// 章节, as B站 marks them on its bar.
	for _, ch := range bp.chapters {
		d.Chapters = append(d.Chapters, shellChapter{At: ch.From, Title: ch.Title})
	}
	d.OnChapter = func(i int) {
		if i >= 0 && i < len(bp.chapters) {
			a.biliSeek(bp, bp.chapters[i].From)
		}
	}

	// 合集: B站's 选集 (a season's episodes, or a video's pages), listed as
	// Douyin lists 合集.
	switch {
	case bp.pgc != nil && len(bp.pgc.Episodes) > 0:
		d.EpisodesName = "合集 · " + bp.pgc.Title
		for i, ep := range bp.pgc.Episodes {
			title := ep.Title
			if title == "" {
				title = ep.LongTitle
			}
			if title == "" {
				title = fmt.Sprintf("第%d集", i+1)
			}
			d.Episodes = append(d.Episodes, shellEpisode{Title: title})
		}
		d.Current = bp.pgcEpIdx
		pgc := bp.pgc
		d.OnEpisode = func(i int) {
			if i == bp.pgcEpIdx { // the one playing: nothing steps
				return
			}
			next := ""
			if i >= 0 && i < len(pgc.Episodes) {
				next = pgc.Episodes[i].Cover
			}
			a.biliBeginSlide(bp, next, onOff(i >= bp.pgcEpIdx, 1, -1))
			a.biliPlayPGCEpisode(i)
		}
	case len(bp.detail.Pages) > 1:
		d.EpisodesName = "合集 · " + bp.video.Title
		for i, part := range bp.detail.Pages {
			title := part.Part
			if title == "" {
				title = fmt.Sprintf("P%d", part.Index)
			}
			d.Episodes = append(d.Episodes, shellEpisode{Title: fmt.Sprintf("P%d  %s", i+1, title)})
		}
		d.Current = bp.partIdx
		d.OnEpisode = func(i int) {
			if i == bp.partIdx { // the one playing: nothing steps
				return
			}
			a.biliBeginSlide(bp, bp.video.Cover, onOff(i >= bp.partIdx, 1, -1))
			a.biliPlayPart(i)
		}
	case bp.detail.Season != nil && len(bp.detail.Season.Episodes) > 1:
		d.EpisodesName = "合集 · " + bp.detail.Season.Title
		eps := bp.detail.Season.Episodes
		for i, ep := range eps {
			title := ep.Title
			if title == "" {
				title = fmt.Sprintf("第%d集", i+1)
			}
			d.Episodes = append(d.Episodes, shellEpisode{Title: title})
			if ep.BVID != "" && ep.BVID == bp.video.BVID {
				d.Current = i
			}
		}
		d.OnEpisode = func(i int) { // the collection's own video opens, as Douyin's episodes do
			if i < 0 || i >= len(eps) || eps[i].BVID == bp.video.BVID {
				return
			}
			ep := eps[i]
			a.biliBeginSlide(bp, ep.Cover, onOff(i >= d.Current, 1, -1))
			a.biliOpenVideoAt(bili.Video{
				AID: ep.AID, BVID: ep.BVID, CID: ep.CID, Title: ep.Title,
				Cover: ep.Cover, Duration: ep.Duration,
			}, 0)
		}
	}
	if len(d.Episodes) > 1 {
		d.BarEpisodes = true
		d.OnEpisodes = func() {
			if a.shell.episodes {
				a.shell.episodes = false
				return
			}
			a.shell.closePanels()
			a.shell.episodes = true
		}
	}
	return d
}

// biliShellWorks is MyBili's TA的作品 beside the shell's stage: the uploader's
// videos, a page at a time, as Douyin's sheet lists them (#shell).
type biliShellWorks struct {
	mid     int64
	name    string
	open    bool
	items   []bili.Video
	page    int
	hasMore bool
	loading bool
	err     string
	gen     int
	list    ui.ListState
}

// biliShellWorksOpen shows the uploader's works, loading them first time.
func (a *app) biliShellWorksOpen(bp *biliPlayer) {
	w := &a.shellWorks
	mid := bp.video.Owner.MID
	if mid == 0 {
		return
	}
	fresh := w.mid != mid
	w.mid, w.name, w.open = mid, bp.video.Owner.Name, true
	a.shell.closePanels()
	a.shell.comments = false
	if fresh {
		w.items, w.page, w.hasMore, w.err = nil, 1, true, ""
		a.biliShellLoadWorks(true)
	}
}

// biliShellLoadWorks loads the uploader's videos, a page at a time.
func (a *app) biliShellLoadWorks(reset bool) {
	b := a.bili
	w := &a.shellWorks
	if b == nil || b.svc == nil || w.mid == 0 {
		return
	}
	if reset {
		w.gen++
		w.items, w.page, w.hasMore, w.err = nil, 1, true, ""
	}
	if w.loading || (!w.hasMore && !reset) {
		return
	}
	w.loading = true
	gen, mid, name, svc, page := w.gen, w.mid, w.name, b.svc, max(1, w.page)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), biliRequestTimeout)
		items, hasMore, _, err := svc.SpaceVideos(ctx, mid, page, "pubdate", name)
		cancel()
		a.post(func() {
			if a.bili != b || w.gen != gen {
				return
			}
			w.loading = false
			if err != nil {
				w.err = err.Error()
				return
			}
			w.items = append(w.items, items...)
			w.page, w.hasMore = page+1, hasMore
		})
	}()
}

// biliShellWorksPanel is the panel itself: the covers, their titles, and the
// button that puts it away.
func (a *app) biliShellWorksPanel(c *ui.Context) {
	w := &a.shellWorks
	if !w.open || w.mid == 0 {
		return
	}
	if len(w.items) == 0 && !w.loading && w.err == "" && w.hasMore {
		a.biliShellLoadWorks(false)
	}
	ui.Column(c.Key("shell-works")).Absolute().Right(10).Top(56).Bottom(64).Width(340).
		Radius(12).Clip().Background(ui.Hex("#1d1e27")).Border(0.5, ui.RGBA(255, 255, 255, 0.14)).
		Shadow(0, 12, 32, -8, ui.RGBA(0, 0, 0, 0.55)).Children(func() {
		ui.Row(c).Padding(12, 8, 8, 12).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tl(w.name)).FontSize(13).FontWeight(700).TextColor(white).Grow(1).SingleLine().MinWidth(0)
			if iconButton(c.Key("shell-works-close"), iconClose, 14, vid.muted, "关闭 TA 的作品").Clicked() {
				w.open = false
			}
		})
		switch {
		case w.err != "":
			ui.Text(c, tl(w.err)).FontSize(12).TextColor(vid.muted).Padding(10, 0, 10, 12)
		case len(w.items) == 0 && w.loading:
			ui.Text(c, tl("载入中…")).FontSize(12).TextColor(vid.muted).Padding(10, 0, 10, 12)
		case len(w.items) == 0:
			ui.Text(c, tl("TA 还没有作品")).FontSize(12).TextColor(vid.muted).Padding(10, 0, 10, 12)
		}
		ui.Scroll(c.Key("shell-works-list")).Grow(1).Children(func() {
			for i, v := range w.items {
				row := ui.ButtonBase(c.Key(fmt.Sprintf("shell-work-%d", i))).Height(64).Padding(6, 10).Gap(8).
					AlignItems(ui.Center).FocusRing(false).Label(tl(v.Title))
				if row.Hovered() {
					row.Background(ui.RGBA(255, 255, 255, 0.08))
				}
				row.Children(func() {
					ui.Box(c).Width(88).Height(50).Radius(6).Clip().Background(vid.press).Children(func() {
						if b := a.bili; b != nil && b.img != nil && v.Cover != "" {
							if bmp := b.img.getSized(bili.ResizeImageURL(v.Cover, 176, 100), avatarEdge); bmp != nil {
								ui.Image(c, bmp).Fill().Fit(ui.Cover)
							}
						}
						if v.PayBadge != "" {
							ui.Box(c).Absolute().Bottom(4).Left(4).PassThrough().Children(func() { biliPayBadge(c, v.PayBadge) })
						}
					})
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
						ui.Text(c, tl(v.Title)).FontSize(12.5).TextColor(white).MaxLines(2)
						ui.Text(c, fmt.Sprintf("%s · %s", biliCount(v.Stat.View), clock(v.Duration))).
							FontSize(11).TextColor(vid.faint).SingleLine()
					})
				})
				if row.Clicked() {
					w.open = false
					a.biliOpenVideoAt(v, 0)
				}
			}
		})
	})
}

// biliShellCaption is MyBili's caption as the shell draws it: its words, and
// its #话题 a search away, as Douyin's are.
func (a *app) biliShellCaption(c *ui.Context, key, text string, lines int, hovered *bool) ui.Element {
	size, ink := float32(13.5), ui.RGBA(255, 255, 255, 0.88)
	style := func(e ui.Element) ui.Element {
		e = e.FontSize(size).TextColor(ink).TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4))
		if lines > 0 {
			e = e.MaxLines(lines)
		}
		return e
	}
	marks := shellDescMarks(text)
	if len(marks) == 0 {
		return style(ui.Text(c.Key(key), tl(text)))
	}
	// One paragraph: its plain runs before the first mark, then each mark and
	// the plain text after it in order (RichText), so that no run is drawn
	// twice and a link keeps its place in the sentence.
	rt := ui.RichText(c.Key(key), ui.Span{Text: text[:marks[0].start]})
	last := marks[0].start
	return style(rt).Children(func() {
		for _, m := range marks {
			if last < m.start {
				ui.RichText(c, ui.Span{Text: text[last:m.start]})
			}
			label := text[m.start:m.end]
			b := ui.Link(c.Key("shell-link:"+strconv.Itoa(m.start)), tl(label), "").FontSize(size).
				DecorationColor(ui.RGBA(0, 0, 0, 0))
			over := b.Hovered()
			b.TextColor(onOff(over, white, ui.Hex("#7ea2ff"))).TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4))
			if over && hovered != nil {
				*hovered = true
			}
			if b.Clicked() {
				if m.url {
					a.biliOpenDescLink(label)
				} else { // the topic's search, over the video, paused (bili_state.go)
					a.biliSearchWord(strings.TrimPrefix(label, "#"))
				}
			}
			last = m.end
		}
		if last < len(text) {
			ui.RichText(c, ui.Span{Text: text[last:]})
		}
	})
}

// shellDescMark is a link in a caption: where it starts and ends in the text,
// and whether it is a web address (or a video's) rather than a #话题.
type shellDescMark struct {
	start, end int
	url        bool
}

// shellDescMarks finds the web addresses, the BV videos and the #话题 in a
// caption, in the order they read, without overlapping each other.
func shellDescMarks(text string) []shellDescMark {
	var out []shellDescMark
	for _, m := range biliLinkPattern.FindAllStringIndex(text, -1) {
		link := strings.TrimRight(text[m[0]:m[1]], ".,;:!?)]}")
		if link == "" {
			continue
		}
		out = append(out, shellDescMark{m[0], m[0] + len(link), true})
	}
	for _, m := range shellHashTags(text) {
		covered := false
		for _, u := range out {
			if m[0] < u.end && u.start < m[1] {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, shellDescMark{m[0], m[1], false})
		}
	}
	slices.SortFunc(out, func(x, y shellDescMark) int { return x.start - y.start })
	return out
}

// shellHashTags finds the #话题 of a text: where each starts and ends.
func shellHashTags(text string) [][2]int {
	var out [][2]int
	for i := 0; i < len(text); i++ {
		if text[i] != '#' {
			continue
		}
		j := i + 1
		for j < len(text) {
			r := rune(text[j])
			if r == ' ' || r == '\n' || r == '\t' || r == '#' {
				break
			}
			j++
		}
		if j > i+1 {
			out = append(out, [2]int{i, j})
		}
		i = j - 1
	}
	return out
}

// shellToggleMute mutes the app, or brings its sound back, as the speaker does.
func (a *app) shellToggleMute() {
	if a.muted || a.volume == 0 {
		v := a.volume
		if v == 0 {
			v = 0.5
		}
		a.setVolume(v, false)
		return
	}
	a.setVolume(a.volume, true)
}

// biliShellFits tells that the touch player shell draws bp: a video that is
// not an error, and not playing in 小窗.
func (a *app) biliShellFits(bp *biliPlayer) bool {
	return a.playerShell && bp != nil && bp.errMsg == "" && !a.pipOn
}

// biliBeginSlide sets the covers that slide as bp steps to another video of its
// 合集, as Douyin's step does: from its cover, to next's where it is known.
// Nothing slides where the step shows the same cover, as a video's pages do.
func (a *app) biliBeginSlide(bp *biliPlayer, next string, dir int) {
	if bp == nil {
		return
	}
	from := bp.video.Cover
	if next == "" || from == next {
		return
	}
	a.shell.slideFrom, a.shell.slideTo = from, next
	a.shell.slideDir, a.shell.slideAt = onOff(dir < 0, -1, 1), time.Now()
	a.shell.slideSeq++
}

// biliStepTarget is what biliStepPart would step to, and its cover: false where
// it steps nowhere — the first or last of a collection — which must not animate.
func (a *app) biliStepTarget(delta int) (string, bool) {
	if a.bili == nil || a.bili.player == nil || delta == 0 {
		return "", false
	}
	bp := a.bili.player
	if bp.pgc != nil && len(bp.pgc.Episodes) > 1 {
		next := bp.pgcEpIdx + delta
		if next >= 0 && next < len(bp.pgc.Episodes) {
			return bp.pgc.Episodes[next].Cover, true
		}
		return "", false
	}
	if len(bp.detail.Pages) > 1 {
		next := bp.partIdx + delta
		if next >= 0 && next < len(bp.detail.Pages) {
			return bp.video.Cover, true // a video's pages share its cover
		}
		return "", false
	}
	if pl := bp.playlist; pl != nil {
		next := pl.pos + delta
		if next >= 0 && next < len(pl.queue) && pl.queue[next] >= 0 && pl.queue[next] < len(pl.items) {
			return pl.items[pl.queue[next]].Cover, true
		}
		return "", false
	}
	if idx := bp.seasonEpIndex(); idx >= 0 {
		next := idx + delta
		if next >= 0 && next < len(bp.detail.Season.Episodes) {
			return bp.detail.Season.Episodes[next].Cover, true
		}
	}
	return "", false
}

// biliPublished is when a B站 video was posted, as Douyin writes a date.
// biliShellDate is when the video was posted, as Douyin writes a date: from
// the card that opened it, or from its detail, which the view API always sends.
func biliShellDate(bp *biliPlayer) string {
	for _, v := range []bili.Video{bp.video, bp.detail.Video} {
		if !v.PubDate.IsZero() {
			return ago(v.PubDate, time.Now())
		}
		if s := strings.TrimSpace(v.PubText); s != "" {
			return s
		}
	}
	return ""
}
