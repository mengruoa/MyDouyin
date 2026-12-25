package app

import (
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
	rating, titleTag := "", ""
	if bp.pgc != nil {
		if score := strings.TrimSpace(bp.pgc.Score); score != "" && score != "0" && score != "0.0" {
			rating = score
		}
	}
	if bp.isPGCContent() {
		if ep, ok := bp.currentPGCEpisode(); ok {
			titleTag = pgcEpisodeLabel(ep)
		}
	}
	desc := shellTextOf(intro, shellTopics(bp.detail.Tags))
	d := shellData{
		Author:     bp.video.Owner.Name,
		Date:       biliShellDate(bp),
		Title:      bp.video.Title,
		Desc:       desc,
		Avatar:     bp.video.Owner.Avatar,
		TitleTag:   titleTag,
		Rating:     rating,
		HideAvatar: bp.isPGCContent(),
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
		Debug:               func() []shellInfoRow { return a.biliPlaybackInfo(bp) },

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
		Actions: []shellAction{
			{Label: onOff(bp.hasCollection(), "分 P 下载…", "下载视频"), OnClick: func() { a.biliTriggerDownload(bp) }},
			{Label: "下载列表", OnClick: func() { a.dl.open = true }},
			{Label: "在浏览器打开", OnClick: func() {
				go func() { _ = openExternalBrowser("https://www.bilibili.com/video/" + bp.video.BVID) }()
			}},
		},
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
			a.biliPlaySeasonEpisodeFor(bp, ep)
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

// biliShellWorks is the retired overlay's state, kept so the app's existing
// field keeps its type; works now live in the player's right sidebar.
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

// biliShellWorksOpen shows the uploader's works in the player's own right
// sidebar, on TA的作品, as tapping the avatar in B站's app does.
func (a *app) biliShellWorksOpen(bp *biliPlayer) {
	if bp == nil || bp.isPGCContent() || bp.video.Owner.MID == 0 {
		return
	}
	a.shell.closePanels()
	a.shell.comments = true
	bp.drawerOpen = true
	a.biliSelectDrawerTab(bp, biliDrawerTabWorks)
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
// not an error.
func (a *app) biliShellFits(bp *biliPlayer) bool {
	return bp != nil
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
