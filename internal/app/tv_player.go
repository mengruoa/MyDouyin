package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/aisub"
	"douyin/internal/hg"
	"douyin/internal/hub"
	"douyin/internal/media"
	"douyin/internal/tvbox"
)

const (
	tvDrawerEpisodes   = 0
	tvDrawerDetail     = 1
	tvEpisodeGroupSize = 30
	tvEpisodeGroupMin  = 40 // fewer episodes show in one list
	tvSaveEvery        = 5 * time.Second
)

// tvExtMode is where a VOD episode plays when 默认使用外部播放器打开 is on.
type tvExtMode uint8

const (
	tvExtAuto    tvExtMode = iota // follow the setting
	tvExtHanded                   // the external player has it; the built-in one stays closed
	tvExtBuiltIn                  // the built-in player, chosen by hand or after a failed handoff
)

// tvTrackProvider exposes container audio tracks and live-collected embedded
// subtitles from the active playback stream (implemented by *media.Live).
type tvTrackProvider interface {
	MKVTracks() (audio []media.AudioTrack, activeAudio uint64, subs []media.SubtitleTrack)
	MKVSubtitleAt(trackNum uint64, at time.Duration) string
}

// tvPlayer is MyTV's active player: a VOD episode on one route, or a live
// channel on one of its lines. Both share the stage, controls and drawer.
type tvPlayer struct {
	live bool

	// VOD
	site          tvbox.Site
	vod           tvbox.Vod
	detail        tvbox.VodDetail
	detailLoading bool
	detailLoaded  bool
	detailErr     string
	detailGen     int
	routeIdx      int
	epIdx         int
	epGroup       int
	wantRoute     string
	pendingRoute  string // selected before the spider returned its episodes
	wantEp        int
	favorite      bool

	// 片源: the same title on other sites or netdisks, from 同片归并.
	altSources  []tvbox.Vod
	altIdx      int
	triedRoutes map[int]bool
	triedAlts   map[int]bool

	// OpenList / WebDAV files resolve without a site. Directory episodes
	// keep their own cover, title and history, keyed by server path.
	remoteLib     *tvbox.RemoteLibrary
	remoteFiles   map[string]tvbox.RemoteEntry
	remoteReverse bool

	// Live
	channel   tvbox.LiveChannel
	lineIdx   int
	lineTries int

	res       *tvbox.PlayResult
	streamIdx int

	pl       players
	loading  bool
	status   string
	cancel   context.CancelFunc
	loadGen  int
	errMsg   string
	qrApp    string // the app a spider's QR login asked for while resolving, "网盘" when it named none; it asks once
	paused   bool
	finished bool
	seeking  bool
	dragging bool
	resume   time.Duration
	lastAt   time.Duration
	seekTo   time.Duration
	seekWait seekWait
	dragAt   float32

	hud hgStageHUD

	// 片头片尾: the title's skip rule, and where a freshly opened stream
	// starts, settled once its duration is known (AVPlayer reports 0 at first).
	skip         tvbox.SkipRule
	introDone    bool // the intro was skipped once this episode
	startPending bool
	startAt      time.Duration

	cast *tvCast // the DLNA session, nil when not casting

	ext     tvExtMode
	extName string // the external player the episode was handed to

	cues       []tvbox.SubtitleCue
	cueIndex   tvbox.SubtitleIndex
	subIdx     int // -1 off
	subLoading bool
	subGen     int

	// Container-embedded MKV tracks (multi-audio + live-extracted text subtitles).
	audioTracks   []media.AudioTrack
	audioTrackNum uint64
	wantAudioNum  uint64
	embedSubs     []media.SubtitleTrack
	embedSubNum   uint64 // active embedded subtitle track number; 0 = off
	embedSubAuto  bool   // true once initial auto-selection ran or user chose/cleared

	// 4K 海外源 and 在线字幕: the title's every.film IDs, looked up once and
	// shared by both. onlineSubs marks tracks from the open web, fetched
	// without the stream's request headers.
	meta             *tvbox.EveryfilmMeta
	movyLoading      bool
	movyGen          int
	movyNode         string // the pinned upstream server, "" = auto
	movyNodeUsed     string // the node serving the current 4K picture
	movy4K           bool   // the current picture is the Movy 4K stream
	movyNodeOpen     bool
	onlineSubLoading bool
	onlineSubs       map[string]bool

	hintDismissed bool
	lastSave      time.Time
}

func (tp *tvPlayer) failed() bool {
	return tp != nil && (tp.errMsg != "" || tp.detailErr != "")
}

func (tp *tvPlayer) route() (tvbox.PlayRoute, bool) {
	if tp == nil || tp.routeIdx < 0 || tp.routeIdx >= len(tp.detail.Routes) {
		return tvbox.PlayRoute{}, false
	}
	return tp.detail.Routes[tp.routeIdx], true
}

func (tp *tvPlayer) episodes() []tvbox.Episode {
	r, _ := tp.route()
	return r.Episodes
}

func (tp *tvPlayer) episode() (tvbox.Episode, bool) {
	eps := tp.episodes()
	if tp.epIdx < 0 || tp.epIdx >= len(eps) {
		return tvbox.Episode{}, false
	}
	return eps[tp.epIdx], true
}

// sourceLabel names where the VOD comes from: the site's protocol or the
// netdisk's kind.
func (tp *tvPlayer) sourceLabel() string {
	if tp.remoteLib != nil {
		return tvJoin(tp.site.Name, tp.remoteLib.Kind.Label())
	}
	return tvJoin(tp.site.Name, tp.site.Type.Label())
}

func (tp *tvPlayer) title() string {
	if tp.live {
		return tp.channel.Name
	}
	return tvFirst(tp.vod.Title, tp.detail.Vod.Title, tp.vod.ID)
}

var tvEpSeasonRe = regexp.MustCompile(`(?i)\bs0*([1-9]\d?)e0*([1-9]\d?\d?)\b`)

func (tp *tvPlayer) year() string {
	if y := tvFirst(tp.vod.Year, tp.detail.Vod.Year); y != "" {
		return y
	}
	for _, s := range []string{tp.vod.Title, tp.detail.Vod.Title} {
		if _, _, y := tvbox.ParseVodTitle(s); y != "" {
			return y
		}
	}
	return ""
}

func (tp *tvPlayer) explicitSeason() int {
	for _, s := range []string{tp.vod.Title, tp.detail.Vod.Title} {
		if _, season, _ := tvbox.ParseVodTitle(s); season > 0 {
			return season
		}
	}
	return 0
}

// series reports whether the VOD has episodes or names a season, so lookups ask for a TV show.
func (tp *tvPlayer) series() bool {
	return tp.remoteLib == nil && (len(tp.episodes()) > 1 || tp.explicitSeason() > 0)
}

// seasonEpisode is the 1-based season and episode sent upstream; a movie is 1/1.
func (tp *tvPlayer) seasonEpisode() (int, int) {
	if tp.series() {
		season := tp.explicitSeason()
		if season <= 0 {
			if ep, ok := tp.episode(); ok {
				if m := tvEpSeasonRe.FindStringSubmatch(ep.Name); m != nil {
					s, _ := strconv.Atoi(m[1])
					e, _ := strconv.Atoi(m[2])
					if s > 0 && e > 0 {
						return s, e
					}
				}
			}
			season = 1
		}
		return season, max(1, tp.epIdx+1)
	}
	return 1, 1
}

// streamURL is the address playing (or to play): the chosen quality, the
// resolved URL, or the live line.
func (tp *tvPlayer) streamURL() string {
	if tp.live {
		if tp.lineIdx >= 0 && tp.lineIdx < len(tp.channel.URLs) {
			return tp.channel.URLs[tp.lineIdx]
		}
		return ""
	}
	if tp.res == nil {
		return ""
	}
	if tp.streamIdx >= 0 && tp.streamIdx < len(tp.res.Streams) && tp.res.Streams[tp.streamIdx].URL != "" {
		return tp.res.Streams[tp.streamIdx].URL
	}
	return tp.res.URL
}

func (tp *tvPlayer) headers() map[string]string {
	if tp.live {
		return tp.channel.Headers
	}
	if tp.res == nil {
		return nil
	}
	return tp.res.Headers
}

func (tp *tvPlayer) stageKey() string {
	if tp.live {
		return fmt.Sprintf("live:%s:%d", tp.channel.Name, tp.lineIdx)
	}
	return fmt.Sprintf("%s:%s:%d:%d", tp.site.Key, tp.vod.ID, tp.routeIdx, tp.vodEpisodeIndex())
}

func (tp *tvPlayer) resetContainerTracks() {
	tp.audioTracks, tp.audioTrackNum, tp.wantAudioNum = nil, 0, 0
	tp.embedSubs, tp.embedSubNum, tp.embedSubAuto = nil, 0, false
}

func (tp *tvPlayer) trackProvider() tvTrackProvider {
	if tp == nil {
		return nil
	}
	if tp.pl.live != nil {
		return tp.pl.live
	}
	if p, ok := tp.pl.vp.(tvTrackProvider); ok {
		return p
	}
	return nil
}

func (tp *tvPlayer) hasSubtitleActive() bool {
	return (tp.subIdx >= 0 && len(tp.cues) > 0) || tp.embedSubNum != 0
}

func (tp *tvPlayer) activeSubtitle(at time.Duration) string {
	if tp.embedSubNum != 0 {
		if prov := tp.trackProvider(); prov != nil {
			return prov.MKVSubtitleAt(tp.embedSubNum, at)
		}
		return ""
	}
	if tp.subIdx >= 0 && len(tp.cues) > 0 {
		return tp.cueIndex.Active(at)
	}
	return ""
}

func (tp *tvPlayer) releasePlayer() {
	if tp == nil {
		return
	}
	if tp.cancel != nil {
		tp.cancel()
		tp.cancel = nil
	}
	tp.loading = false
	tp.loadGen++
	tp.pl.close()
	tp.pl = players{}
	tp.seeking = false
}

func (tp *tvPlayer) isSeeking() bool {
	if tp.pl.live != nil {
		return tp.pl.live.Seeking()
	}
	if cp, ok := tp.pl.vp.(hgClockPlayer); ok {
		return cp.Seeking()
	}
	return false
}

func (tp *tvPlayer) at() time.Duration {
	switch {
	case tp.pl.live != nil:
		if p, ok := tp.pl.vp.(*streamPlayer); ok {
			p.update()
		}
		return tp.pl.live.Position()
	case tp.pl.vp != nil:
		if cp, ok := tp.pl.vp.(hgClockPlayer); ok {
			return cp.Position()
		}
	}
	return tp.resume
}

func (tp *tvPlayer) currentPos() time.Duration {
	if tp.seeking && tp.isSeeking() {
		return tp.seekTo
	}
	return tp.at()
}

func (tp *tvPlayer) duration() time.Duration {
	if tp.live || tp.pl.vp == nil {
		return 0
	}
	if tp.pl.live != nil {
		if d := tp.pl.live.Duration(); d > 0 {
			return d
		}
	}
	if sp, ok := tp.pl.vp.(*streamPlayer); ok && sp.engine != nil && sp.engine.Duration() > 0 {
		return sp.engine.Duration()
	}
	if cp, ok := tp.pl.vp.(hgClockPlayer); ok {
		return cp.Duration()
	}
	return 0
}

func (tp *tvPlayer) ended(at, dur time.Duration) bool {
	if tp.live || tp.pl.vp == nil || tp.paused || tp.finished || (tp.seeking && tp.isSeeking()) {
		return false
	}
	if errors.Is(tp.pl.vp.Err(), io.EOF) {
		return true
	}
	if sp, ok := tp.pl.vp.(*streamPlayer); ok && sp.engine != nil && sp.engine.Ended() {
		return true
	}
	return dur > 2*time.Second && at >= dur-300*time.Millisecond
}

func (tp *tvPlayer) applyVolume(gain float64, muted bool) {
	if tp.pl.live != nil {
		tp.pl.live.SetLoudnessNorm(loudnessNormNow.Load())
		tp.pl.live.SetMuted(muted)
		tp.pl.live.SetVolume(gain)
	}
	if cp, ok := tp.pl.vp.(hgClockPlayer); ok {
		cp.SetMuted(muted)
		cp.SetVolume(gain)
	}
}

func (tp *tvPlayer) applySpeed(speed float64) {
	if tp.live || speed <= 0 {
		return
	}
	if tp.pl.live != nil {
		tp.pl.live.SetSpeed(speed)
	}
	if cp, ok := tp.pl.vp.(hgClockPlayer); ok {
		cp.SetSpeed(speed)
	}
}

func (tp *tvPlayer) playMedia(gain float64, muted bool) {
	if tp.pl.vp == nil {
		return
	}
	tp.pl.vp.Play()
	tp.applyVolume(gain, muted)
	if tp.pl.live != nil {
		tp.pl.live.Play()
	}
}

func (tp *tvPlayer) pauseMedia() {
	if tp.pl.vp == nil {
		return
	}
	tp.pl.vp.Pause()
	if tp.pl.live != nil {
		tp.pl.live.Pause()
	}
}

func (tp *tvPlayer) seekMedia(t time.Duration) {
	if tp.pl.live != nil {
		tp.pl.live.Seek(t)
	}
	if cp, ok := tp.pl.vp.(hgClockPlayer); ok {
		cp.Seek(t)
	}
	tp.seekTo, tp.seeking = t, true
	tp.lastAt, tp.resume = t, t
	tp.finished = false
}

// --- App-level lifecycle & controls ---

func (a *app) tvPlaying() bool {
	if a.mode != modeTVBox || a.tv == nil {
		return false
	}
	top := a.tv.top()
	return top != nil && top.kind == tvPagePlayer
}

func (a *app) tvLivePlaying() bool {
	if a.mode != modeTVBox || a.tv == nil {
		return false
	}
	top := a.tv.top()
	return top != nil && top.kind == tvPageLive
}

func (a *app) tvApplyVolume(gain float64, muted bool) {
	if a.tv != nil && a.tv.player != nil {
		a.tv.player.applyVolume(gain, muted)
	}
}

func (a *app) tvApplySpeed(speed float64) {
	if a.tv != nil && a.tv.player != nil {
		a.tv.player.applySpeed(speed)
	}
}

func (a *app) tvStopPlayer() {
	if a.tv != nil && a.tv.player != nil {
		a.tvCheckpoint(true)
		tp := a.tv.player
		a.tvCastStop(tp)
		tp.releasePlayer()
		tp.detailGen++
		tp.subGen++
		a.tv.player = nil
	}
	a.dropPicture(modeTVBox)
	if a.theater || a.fullScreen() {
		a.setFullScreen(false)
	}
}

// tvEnsurePlayerResumed reopens the stream at its saved position when
// returning to MyTV after tvSuspend released it.
func (a *app) tvEnsurePlayerResumed() {
	t := a.tv
	if t == nil || t.player == nil {
		return
	}
	tp := t.player
	if tp.pl.vp != nil || tp.loading || tp.detailLoading || tp.failed() || tp.finished || tp.ext == tvExtHanded {
		return
	}
	switch {
	case tp.live || tp.res != nil:
		a.tvOpenStream(tp, tp.resume)
	case !tp.detailLoaded:
		a.tvLoadDetail(tp)
	default: // suspended while the address was resolving
		a.tvPlayEpisode(tp.routeIdx, max(0, tp.epIdx), tp.resume)
	}
}

func (a *app) tvPlayerEscape() bool {
	if a.tv == nil || a.tv.player == nil {
		return false
	}
	if a.shell.anyPanel() {
		a.shell.closePanels()
		return true
	}
	return false
}

// tvCheckpoint saves the VOD episode and position to MyTV's history and the
// cross-mode timeline, at most every tvSaveEvery unless forced.
func (a *app) tvCheckpoint(force bool) {
	t := a.tv
	if t == nil || t.player == nil || t.player.live {
		return
	}
	tp := t.player
	ep, ok := tp.episode()
	if !ok || tp.vod.ID == "" {
		return
	}
	pos := tp.currentPos()
	if pos <= 0 && tp.ext != tvExtHanded {
		return
	}
	now := time.Now()
	if !force && !tp.lastSave.IsZero() && now.Sub(tp.lastSave) < tvSaveEvery {
		return
	}
	tp.lastSave = now
	route, _ := tp.route()
	dur := tp.duration()
	epIdx := tp.vodEpisodeIndex()
	if t.store != nil {
		_ = t.store.SaveHistory(tvbox.HistoryEntry{
			SiteKey:     tp.site.Key,
			SiteName:    tp.site.Name,
			VodID:       tp.vod.ID,
			Title:       tp.title(),
			CoverURL:    tp.vod.CoverURL,
			RouteFlag:   route.Flag,
			EpisodeIdx:  epIdx,
			EpisodeName: ep.Name,
			Position:    pos,
			Duration:    dur,
			UpdatedAt:   now,
		})
	}
	a.recordItem(hub.Item{
		Source:   hub.TVBox,
		ID:       tvHubEncodeID(tp.site.Key, tp.vod.ID),
		Episode:  epIdx + 1,
		Title:    tp.title(),
		Author:   tvJoin(tp.site.Name, ep.Name),
		Cover:    tp.vod.CoverURL,
		Duration: dur,
		Progress: pos,
	})
}

// vodEpisodeIndex identifies the episode within its VOD. Each remote file
// is its own VOD regardless of its position in the directory playlist.
func (tp *tvPlayer) vodEpisodeIndex() int {
	if tp.remoteLib != nil {
		return 0
	}
	return tp.epIdx
}

func (a *app) tvTogglePlay() {
	if a.tv == nil || a.tv.player == nil {
		return
	}
	tp := a.tv.player
	if tp.pl.vp == nil {
		return
	}
	if tp.finished {
		tp.finished = false
		tp.seekMedia(0)
		tp.seekWait.start()
		tp.paused = false
		tp.playMedia(a.sound(modeTVBox))
		return
	}
	tp.paused = !tp.paused
	if tp.paused {
		a.tvCheckpoint(true)
		tp.pauseMedia()
	} else {
		volumeNow.Store(a.loudness())
		tp.playMedia(a.sound(modeTVBox))
	}
}

func (a *app) tvSeek(tp *tvPlayer, target time.Duration) {
	if tp == nil || tp.live || tp.pl.vp == nil {
		return
	}
	if dur := tp.duration(); dur > time.Second {
		target = min(target, dur-time.Second)
	}
	tp.seekMedia(max(0, target))
	tp.seekWait.start()
}

func (a *app) tvSeekRelative(d time.Duration) {
	if a.tv != nil && a.tv.player != nil {
		tp := a.tv.player
		a.tvSeek(tp, tp.currentPos()+d)
	}
}

func (a *app) tvStepEpisode(delta int) {
	if a.tv == nil || a.tv.player == nil || a.tv.player.live {
		return
	}
	tp := a.tv.player
	next := tp.epIdx + delta
	if next >= 0 && next < len(tp.episodes()) {
		a.tvPlayEpisode(tp.routeIdx, next, 0)
	}
}

// --- Opening a VOD ---

// tvOpenVod opens v, resuming its saved episode and position if any.
func (a *app) tvOpenVod(v tvbox.Vod) {
	t := a.ensureTV()
	epIdx, route, pos := -1, "", time.Duration(0)
	if t.store != nil {
		if h, ok := t.store.LookupHistory(v.SiteKey, v.ID); ok {
			epIdx, route, pos = h.EpisodeIdx, h.RouteFlag, h.Position
		}
	}
	a.tvOpenVodAt(v.SiteKey, v, epIdx, route, pos)
}

// tvOpenVodAt opens v on siteKey at episode epIdx of route (or the first
// route) from progress, waiting for the subscription when it is not loaded.
func (a *app) tvOpenVodAt(siteKey string, v tvbox.Vod, epIdx int, route string, progress time.Duration) {
	t := a.ensureTV()
	if v.Folder && v.ID != "" {
		// Posted: the click comes from inside the poster list, whose state
		// opening the folder resets.
		a.post(func() { a.tvOpenFolder(siteKey, v) })
		return
	}
	if v.ID == "" || v.ID == "msearchdetail" || v.ID == "no_data" {
		// Recommendation walls (e.g. 豆瓣 / 片单) emit items with empty vod_id;
		// clicking them jumps to global search across playable sites.
		if title := strings.TrimSpace(v.Title); title != "" {
			a.tvSearch(title)
		}
		return
	}
	if libID, ok := strings.CutPrefix(siteKey, tvRemotePrefix); ok {
		lib, ok := t.libraryByID(libID)
		if !ok {
			a.toast = "网盘「" + tvFirst(v.SiteName, libID) + "」已被移除"
			return
		}
		a.tvOpenRemoteAt(lib, tvbox.RemoteEntry{LibraryID: lib.ID, LibraryName: lib.Name, Path: v.ID, Name: path.Base(v.ID), CoverURL: v.CoverURL}, progress, nil)
		return
	}
	if t.loaded == nil {
		if len(t.state.Subscriptions) == 0 && t.activeSub.URL == "" {
			a.toast = "请先添加 TVBox 订阅"
			return
		}
		t.pendingOpen = &tvOpenReq{siteKey: siteKey, vod: v, epIdx: epIdx, route: route, progress: progress}
		a.tvEnsureActiveLoaded()
		a.tvEnsureSubLoaded()
		return
	}
	site, ok := t.site(siteKey)
	if !ok {
		a.toast = "当前订阅中没有站点「" + tvFirst(v.SiteName, siteKey) + "」"
		return
	}
	if v.Action != "" {
		a.tvRunSpiderAction(site, v)
		return
	}
	v.SiteKey = site.Key
	v.SiteName = tvFirst(v.SiteName, site.Name)
	tp := &tvPlayer{
		site:      site,
		vod:       v,
		epIdx:     -1,
		wantRoute: route,
		wantEp:    epIdx,
		resume:    max(0, progress),
		subIdx:    -1,
	}
	if t.store != nil {
		tp.favorite = t.store.IsFavorite(site.Key, v.ID)
	}
	if tvIsConfigCenterSite(site) {
		a.tvOpenConfigCard(tp)
		return
	}
	a.tvPushPlayer(&tvPage{kind: tvPagePlayer, title: tp.title()}, tp)
	a.tvLoadDetail(tp)
}

// tvOpenConfigCard opens a config center's card that has no action. 王二小's
// 🐮配置┃中心🐮 cards do their work in the spider's detail, which pops its
// dialog and has nothing to play; the netdisk files 饭太硬's 我的云盘┃配置
// lists beside its config cards play. So the detail decides: the player
// opens only when it has episodes.
func (a *app) tvOpenConfigCard(tp *tvPlayer) {
	t := a.tv
	svc := t.svc
	if svc == nil {
		return
	}
	t.configCardGen++
	gen := t.configCardGen
	a.tvStartEngineUI()
	a.toast = "正在打开「" + tvFirst(tp.vod.Title, "网盘配置") + "」…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		d, err := svc.Detail(ctx, tp.site, tp.vod.ID)
		cancel()
		a.post(func() {
			if a.tv != t || t.configCardGen != gen {
				return
			}
			if err != nil {
				a.toast = "操作失败：" + tvErrorText(err)
				return
			}
			if d == nil || !slices.ContainsFunc(d.Routes, func(r tvbox.PlayRoute) bool { return len(r.Episodes) > 0 }) {
				return
			}
			a.tvPushPlayer(&tvPage{kind: tvPagePlayer, title: tp.title()}, tp)
			a.tvShowDetail(tp, d, nil)
		})
	}()
}

// tvOpenMergedVod opens one title found on several sources: the one watched
// before, else the fastest probed site, else the first; the others become
// the player's 片源.
func (a *app) tvOpenMergedVod(m tvbox.MergedVod) {
	t := a.ensureTV()
	if len(m.Hits) == 0 {
		return
	}
	pick := -1
	if t.store != nil {
		for i, v := range m.Hits {
			if _, ok := t.store.LookupHistory(v.SiteKey, v.ID); ok {
				pick = i
				break
			}
		}
	}
	if pick < 0 {
		pick = max(0, t.fastestProbe(m.Hits))
	}
	prev := t.player
	a.tvOpenVod(m.Hits[pick])
	if tp := t.player; tp != nil && tp != prev && len(m.Hits) > 1 {
		tp.altSources, tp.altIdx = m.Hits, pick
	}
}

// tvSwitchAltSource plays the same title from another 片源, at the same
// episode and position.
func (a *app) tvSwitchAltSource(tp *tvPlayer, idx int) {
	t := a.tv
	if t == nil || tp == nil || idx < 0 || idx >= len(tp.altSources) || idx == tp.altIdx {
		return
	}
	alts, v := tp.altSources, tp.altSources[idx]
	ep, pos := max(0, tp.epIdx), tp.currentPos()
	if tp.epIdx < 0 {
		ep, pos = max(0, tp.wantEp), tp.resume
	}
	a.tvOpenVodAt(v.SiteKey, v, ep, "", pos)
	if nt := t.player; nt != nil && nt != tp {
		nt.altSources, nt.altIdx = alts, idx
	}
}

func (a *app) tvSwitchFallback(tp *tvPlayer, route, ep int, resume time.Duration) {
	if tp.triedRoutes == nil {
		tp.triedRoutes = map[int]bool{}
	}
	tp.triedRoutes[tp.routeIdx] = true
	builtIn := tp.ext == tvExtBuiltIn
	a.tvPlayEpisodeCore(tp, route, ep, resume, false)
	if builtIn {
		tp.ext = tvExtBuiltIn
	}
	tp.status = fmt.Sprintf("当前线路不可用，正在切换 %s…", tvFirst(tp.detail.Routes[route].Flag, fmt.Sprintf("线路 %d", route+1)))
}

// Keep season numbers when matching filenames, but allow EP02 and 第2集
// on routes that omit the season. A duplicate episode number is ambiguous.
func tvEpisodeNumbers(name string) (season, episode int) {
	if m := tvEpSeasonEpRe.FindStringSubmatch(name); m != nil {
		season, _ = strconv.Atoi(m[1])
		episode, _ = strconv.Atoi(m[2])
	} else if m := tvEpShortEpRe.FindStringSubmatch(name); m != nil {
		episode, _ = strconv.Atoi(m[1])
	} else if m := tvEpLeadNumRe.FindStringSubmatch(name); m != nil && len(m[1]) <= 3 {
		episode, _ = strconv.Atoi(m[1])
	}
	return season, episode
}

// Transcoded episodes can arrive in a different order, or omit a file.
func (tp *tvPlayer) transcodeEpisode(eps []tvbox.Episode) int {
	current, ok := tp.episode()
	if !ok {
		return -1
	}
	name := tvCleanEpisodeRaw(current.Name)
	match := -1
	for i, ep := range eps {
		if name == "" || !strings.EqualFold(tvCleanEpisodeRaw(ep.Name), name) {
			continue
		}
		if match >= 0 {
			return -1
		}
		match = i
	}
	if match >= 0 {
		return match
	}
	if season, number := tvEpisodeNumbers(name); number > 0 {
		for i, ep := range eps {
			s, n := tvEpisodeNumbers(tvCleanEpisodeRaw(ep.Name))
			if n != number || season != 0 && s != 0 && season != s {
				continue
			}
			if match >= 0 {
				return -1
			}
			match = i
		}
		return match
	}
	if !tp.series() && len(eps) == 1 {
		// A single movie may be labelled 正片 on one route and by title on the other.
		for _, s := range []string{name, tvCleanEpisodeRaw(eps[0].Name)} {
			if tvEpShortEpRe.MatchString(s) || tvEpSeasonEpRe.MatchString(s) || tvEpLeadNumRe.MatchString(s) {
				return -1
			}
		}
		return 0
	}
	return match
}

var tvOriginalRoute = regexp.MustCompile(`原[画畫]|直[链鏈连連]`)

func tvTranscodeRoute(flag string) bool {
	name, _, _ := strings.Cut(flag, "#")
	return strings.Contains(name, "转码") || strings.Contains(name, "轉碼") || strings.HasSuffix(name, "智") && tvMatchesPanApp(name, "夸克")
}

func (a *app) tvTryTranscode(tp *tvPlayer, resume time.Duration) bool {
	if tp.live || tp.remoteLib != nil || tp.movy4K || tp.cast != nil {
		return false
	}
	src, ok := tp.route()
	if !ok || !tvOriginalRoute.MatchString(src.Flag) || tvTranscodeRoute(src.Flag) {
		return false
	}
	name, group, _ := strings.Cut(src.Flag, "#")
	bare := strings.Trim(tvOriginalRoute.ReplaceAllString(name, ""), " /、-_") == ""
	route, episode := -1, -1
	for i, r := range tp.detail.Routes {
		if tp.triedRoutes[i] || !tvTranscodeRoute(r.Flag) {
			continue
		}
		target, otherGroup, _ := strings.Cut(r.Flag, "#")
		if group != "" && otherGroup != "" && group != otherGroup {
			continue
		}
		if !bare && !tvMatchesPanApp(target, name) {
			continue
		}
		if match := tp.transcodeEpisode(r.Episodes); match >= 0 {
			if route >= 0 { // A bare direct link must have a unique counterpart.
				return false
			}
			route, episode = i, match
			if !bare {
				break
			}
		}
	}
	if route < 0 {
		return false
	}
	a.tvSwitchFallback(tp, route, episode, resume)
	return true
}

// Try another direct route on the same site, then an untried 片源.
func (a *app) tvFallbackVOD(tp *tvPlayer, resume time.Duration) bool {
	if tp == nil || tp.remoteLib != nil {
		return false
	}
	for i, r := range tp.detail.Routes {
		if i == tp.routeIdx || tp.triedRoutes[i] || tvTranscodeRoute(r.Flag) {
			continue
		}
		if tp.epIdx < 0 || tp.epIdx >= len(r.Episodes) || !tvbox.IsDirectMediaURL(r.Episodes[tp.epIdx].URL) {
			continue
		}
		a.tvSwitchFallback(tp, i, tp.epIdx, resume)
		return true
	}
	if len(tp.altSources) <= 1 {
		return false
	}
	tried := tp.triedAlts
	if tried == nil {
		tried = map[int]bool{}
	}
	tried[tp.altIdx] = true
	if len(tried) >= 4 {
		return false
	}
	for off := 1; off < len(tp.altSources); off++ {
		next := (tp.altIdx + off) % len(tp.altSources)
		if tried[next] {
			continue
		}
		name := tvFirst(tp.altSources[next].SiteName, tp.altSources[next].SiteKey)
		a.tvSwitchAltSource(tp, next)
		if nt := a.tv.player; nt != nil && nt != tp {
			nt.triedAlts = tried
			nt.status = fmt.Sprintf("当前片源不可用，正在切换 %s…", name)
		}
		return true
	}
	return false
}

// tvOpenRemoteFile plays a video file of a netdisk library, resuming where
// it was left.
func (a *app) tvOpenRemoteFile(lib tvbox.RemoteLibrary, e tvbox.RemoteEntry) {
	t := a.ensureTV()
	var pos time.Duration
	if t.store != nil {
		if h, ok := t.store.LookupHistory(tvRemotePrefix+lib.ID, e.Path); ok {
			pos = h.Position
		}
	}
	var entries []tvbox.RemoteEntry
	if lib.Kind == tvbox.RemoteOpenList && t.remoteLoaded && !t.remoteLoading && !t.remoteSearchActive &&
		t.remoteLibID == lib.ID && t.remotePath == path.Dir(e.Path) {
		entries = t.remoteEntries
	}
	a.tvOpenRemoteAt(lib, e, pos, entries)
}

// tvOpenRemoteAt opens a netdisk file in its directory playlist, if available.
func (a *app) tvOpenRemoteAt(lib tvbox.RemoteLibrary, e tvbox.RemoteEntry, resume time.Duration, entries []tvbox.RemoteEntry) {
	t := a.ensureTV()
	if t.cine() == nil {
		a.toast = "当前客户端不支持网盘播放"
		return
	}
	v := tvRemoteVod(lib, e)
	v.Remarks = ""
	route := tvbox.PlayRoute{Flag: lib.Kind.Label()}
	start := -1
	var files map[string]tvbox.RemoteEntry
	if len(entries) > 1 {
		files = make(map[string]tvbox.RemoteEntry, len(entries))
		// BrowseRemote already filters non-video files and sorts by name.
		for _, entry := range entries {
			if entry.IsDir {
				continue
			}
			if entry.Path == e.Path {
				start = len(route.Episodes)
			}
			files[entry.Path] = entry
			route.Episodes = append(route.Episodes, tvbox.Episode{Name: entry.Name, URL: entry.Path})
		}
	}
	if start < 0 {
		start, files = 0, nil
		route.Episodes = []tvbox.Episode{{Name: tvFirst(e.Name, path.Base(e.Path)), URL: e.Path}}
	}
	tp := &tvPlayer{
		site:         tvbox.Site{Key: v.SiteKey, Name: lib.Name},
		vod:          v,
		remoteLib:    &lib,
		remoteFiles:  files,
		detailLoaded: true,
		detail:       tvbox.VodDetail{Vod: v, Routes: []tvbox.PlayRoute{route}},
		epIdx:        -1,
		subIdx:       -1,
	}
	if t.store != nil {
		tp.favorite = t.store.IsFavorite(v.SiteKey, v.ID)
	}
	a.tvPushPlayer(&tvPage{kind: tvPagePlayer, title: v.Title}, tp)
	a.tvPlayEpisode(0, start, resume)
}

// tvPushPlayer shows tp on page pg, replacing a player already on top.
func (a *app) tvPushPlayer(pg *tvPage, tp *tvPlayer) {
	t := a.tv
	t.configCardGen++
	t.siteMenuOpen = false
	if top := t.top(); top != nil && top.kind != tvPageSearch {
		if t.player != nil {
			a.tvCheckpoint(true)
			a.tvCastStop(t.player)
			t.player.releasePlayer()
			t.player.detailGen++
			t.player.subGen++
		}
		a.dropPicture(modeTVBox)
		t.stack[len(t.stack)-1] = pg
	} else {
		a.tvStopPlayer()
		t.stack = append(t.stack, pg)
	}
	t.player = tp
}

func (a *app) tvLoadDetail(tp *tvPlayer) {
	t := a.tv
	if t == nil || t.svc == nil {
		return
	}
	tp.detailGen++
	gen, want := tp.detailGen, tp.pendingRoute
	tp.pendingRoute = ""
	tp.detailLoading, tp.detailErr = true, ""
	svc, site, id := t.svc, tp.site, tp.vod.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), tvSiteTimeout(site, false))
		d, err := svc.Detail(ctx, site, id)
		cancel()
		a.post(func() {
			if a.tv != t || t.player != tp || tp.detailGen != gen {
				return
			}
			if want != "" && tp.detailLoaded {
				// Keep the current stream if login was cancelled or the drive is still empty.
				if err != nil || d == nil || !slices.ContainsFunc(d.Routes, func(r tvbox.PlayRoute) bool {
					return r.Flag == want && len(r.Episodes) > 0
				}) {
					tp.detailLoading = false
					a.toast = "片源未返回剧集。若是网盘资源，请在配置中心登录对应网盘后重试。"
					return
				}
				tp.resume = tp.currentPos()
			}
			if want != "" {
				tp.wantRoute = want
			}
			a.tvShowDetail(tp, d, err)
		})
	}()
}

// tvShowDetail shows the detail fetched for the current player tp and plays
// its wanted episode.
func (a *app) tvShowDetail(tp *tvPlayer, d *tvbox.VodDetail, err error) {
	tp.detailLoading = false
	if err == nil && d == nil {
		err = tvbox.ErrNoPlayableURL
	}
	if err != nil {
		tp.detailErr = tvErrorText(err)
		return
	}
	tp.detail = *d
	tp.vod = tvMergeVod(tp.vod, d.Vod)
	if tp.meta == nil && a.tv != nil {
		tp.meta = a.tv.lookupTMDBHint(tp.title(), tp.year(), tp.series())
	}
	routeIdx := tvbox.PickDefaultRoute(d.Routes, tp.wantRoute)
	tp.detailLoaded = len(d.Routes) > 0 && len(d.Routes[routeIdx].Episodes) > 0
	if !tp.detailLoaded {
		tp.detailErr = "这部影片没有可播放的剧集"
		if tp.site.Type == tvbox.SiteSpider {
			tp.detailErr = "片源未返回剧集。若是网盘资源，请在配置中心登录对应网盘后重试。"
		}
		return
	}
	epIdx, resume := tp.wantEp, tp.resume
	if epIdx < 0 || epIdx >= len(d.Routes[routeIdx].Episodes) {
		epIdx, resume = 0, 0
	}
	a.tvPlayEpisode(routeIdx, epIdx, resume)
}

// tvMergeVod keeps what the list knew where the detail leaves it out.
func tvMergeVod(base, d tvbox.Vod) tvbox.Vod {
	out := d
	out.SiteKey, out.SiteName = base.SiteKey, tvFirst(d.SiteName, base.SiteName)
	out.ID = tvFirst(d.ID, base.ID)
	out.Title = tvFirst(d.Title, base.Title)
	out.CoverURL = tvFirst(d.CoverURL, base.CoverURL)
	out.Remarks = tvFirst(d.Remarks, base.Remarks)
	out.Year = tvFirst(d.Year, base.Year)
	out.Area = tvFirst(d.Area, base.Area)
	out.TypeName = tvFirst(d.TypeName, base.TypeName)
	return out
}

// tvPlayEpisode plays episode epIdx of route routeIdx from resume. Watching
// in 4K carries over to the new episode; when that episode has no 4K stream
// it falls back to the site.
func (a *app) tvPlayEpisode(routeIdx, epIdx int, resume time.Duration) {
	t := a.tv
	if t == nil || t.player == nil {
		return
	}
	tp := t.player
	tp.triedRoutes = nil
	a.tvPlayEpisodeCore(tp, routeIdx, epIdx, resume, tp.movy4K || tp.movyLoading)
}

// tvPlayEpisodeCore resets for the episode and resolves it — in 4K when the
// caller keeps the overseas mode, from the site otherwise.
func (a *app) tvPlayEpisodeCore(tp *tvPlayer, routeIdx, epIdx int, resume time.Duration, keepMovy bool) {
	t := a.tv
	if t == nil || t.player != tp {
		return
	}
	if routeIdx < 0 || routeIdx >= len(tp.detail.Routes) || epIdx < 0 || epIdx >= len(tp.detail.Routes[routeIdx].Episodes) {
		return
	}
	if tp.pl.vp != nil && !tp.finished {
		a.tvCheckpoint(true)
	}
	tp.releasePlayer()
	ep := tp.detail.Routes[routeIdx].Episodes[epIdx]
	if file, ok := tp.remoteFiles[ep.URL]; ok && file.Path != tp.vod.ID {
		tp.vod = tvRemoteVod(*tp.remoteLib, file)
		tp.vod.Remarks = ""
		tp.detail.Vod = tp.vod
		tp.favorite = t.store != nil && t.store.IsFavorite(tp.site.Key, tp.vod.ID)
		if page := t.top(); page != nil && page.kind == tvPagePlayer {
			page.title = tp.title()
		}
	}
	if tp.detailLoading {
		tp.detailGen++
		tp.detailLoading = false
	}
	tp.pendingRoute = ""
	tp.routeIdx, tp.epIdx = routeIdx, epIdx
	tp.epGroup = epIdx / tvEpisodeGroupSize
	tp.wantRoute, tp.wantEp = tp.detail.Routes[routeIdx].Flag, epIdx
	tp.res, tp.streamIdx = nil, 0
	tp.cues, tp.subIdx, tp.subLoading = nil, -1, false
	tp.cueIndex = tvbox.SubtitleIndex{}
	tp.subGen++
	tp.resetContainerTracks()
	tp.errMsg, tp.finished, tp.paused, tp.dragging = "", false, false, false
	tp.hintDismissed = false
	tp.resume, tp.lastAt, tp.lastSave = max(0, resume), 0, time.Time{}
	tp.introDone, tp.startPending = false, false
	tp.movy4K, tp.movyLoading = false, false
	tp.movyGen++
	tp.ext, tp.extName = tvExtAuto, ""
	if t.store != nil {
		tp.skip = t.store.GetSkipRule(tp.site.Key, tp.vod.ID)
	}
	if c := tp.cast; c != nil { // the renderer follows to this episode once it opens
		c.releaseProxy()
		tp.cast = &tvCast{dev: c.dev, gen: c.gen + 1}
	}
	if keepMovy {
		a.tvFetchMovy4K(tp, true)
		return
	}
	a.tvResolve(tp)
}

// tvResolve asks the site for the episode's playable address, then opens it.
func (a *app) tvResolve(tp *tvPlayer) {
	t := a.tv
	ep, ok := tp.episode()
	if t == nil || t.svc == nil || !ok {
		return
	}
	route, _ := tp.route()
	if tp.cancel != nil {
		tp.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	tp.cancel = cancel
	tp.loadGen++
	gen := tp.loadGen
	tp.loading, tp.status, tp.errMsg = true, "正在解析播放地址…", ""
	svc, site, cine, lib := t.svc, tp.site, t.cine(), tp.remoteLib
	if site.Type == tvbox.SiteSpider {
		a.tvStartEngineUI()
	}
	go func() {
		rctx, rcancel := context.WithTimeout(ctx, tvSiteTimeout(site, false))
		var res *tvbox.PlayResult
		var err error
		if lib != nil && cine != nil {
			var r *tvbox.RemotePlayResult
			if r, err = cine.PlayRemote(rctx, *lib, ep.URL); r != nil {
				res = &tvbox.PlayResult{URL: r.URL, Headers: r.Headers, Subs: r.Subs, NeedExternalHint: r.NeedExternalHint}
			}
		} else {
			res, err = svc.Play(rctx, site, route.Flag, ep.URL)
		}
		rcancel()
		a.post(func() {
			if a.tv != t || t.player != tp || tp.loadGen != gen || ctx.Err() != nil {
				return
			}
			tp.loading, tp.cancel, tp.status = false, nil, ""
			cancel()
			if err == nil && res == nil {
				err = tvbox.ErrNoPlayableURL
			}
			if err != nil {
				if a.tvTryTranscode(tp, tp.resume) {
					return
				}
				tp.errMsg = tvErrorText(err)
				return
			}
			tp.res = res
			if res.Message != "" {
				a.toast = res.Message
			}
			if len(res.Subs) > 0 {
				a.tvLoadSubtitle(tp, tvPickSubtitle(res.Subs))
			}
			if tp.streamURL() == "" {
				if a.tvTryTranscode(tp, tp.resume) {
					return
				}
				tp.errMsg = tvErrorText(onOff(res.Parse || res.JX, tvbox.ErrNeedWebSniff, tvbox.ErrNoPlayableURL))
				return
			}
			if res.Parse && !tvbox.IsDirectMediaURL(tp.streamURL()) {
				if a.tvTryTranscode(tp, tp.resume) || a.tvFallbackVOD(tp, tp.resume) {
					return
				}
				tp.errMsg = tvErrorText(tvbox.ErrNeedWebSniff)
				return
			}
			a.tvOpenStream(tp, tp.resume)
		})
	}()
}

// tvOpenStream opens tp's current stream address in the built-in player, or
// hands a VOD episode to the external one when 默认使用外部播放器打开 is on.
func (a *app) tvOpenStream(tp *tvPlayer, resume time.Duration) {
	a.tvOpenStreamCore(tp, resume, false)
}

func (a *app) tvOpenStreamCore(tp *tvPlayer, resume time.Duration, keepPaused bool) {
	t := a.tv
	if t == nil || t.svc == nil {
		return
	}
	url := tp.streamURL()
	if url == "" {
		tp.errMsg = tvErrorText(tvbox.ErrNoPlayableURL)
		return
	}
	if t.state.DefaultExternalPlayer && !tp.live && tp.cast == nil && tp.ext != tvExtBuiltIn {
		tp.resume = max(0, resume)
		a.tvHandoff(tp, true)
		return
	}
	tp.releasePlayer()
	ctx, cancel := context.WithCancel(context.Background())
	tp.cancel = cancel
	gen := tp.loadGen
	pauseOnOpen := a.pauseOnOpen()
	tp.loading, tp.errMsg = true, ""
	tp.status = onOff(tp.live, "正在连接直播源…", "正在打开视频流…")
	openFn := a.openTVStream
	if openFn == nil {
		openFn = openStreamPlayers
	}
	native := a.win != nil && media.NativeAvailable
	// SplitAudio: a change of speed would stall a video Media Foundation
	// plays with its sound (#26).
	client := onOff(tp.live, t.svc.LiveMediaClient(), t.svc.MediaClient())
	opts := media.StreamOptions{
		Headers:    tp.headers(),
		Client:     client,
		FilterAds:  !tp.live && t.state.AdsFiltered(),
		SplitAudio: !tp.live,
		AudioTrack: tp.wantAudioNum,
	}
	vod := !tp.live
	go func() {
		pl, err := openFn(ctx, url, opts, native, vod)
		a.post(func() { a.tvFinishStream(tp, gen, ctx, cancel, pl, resume, keepPaused || pauseOnOpen(), err) })
	}()
}

func (a *app) tvFinishStream(tp *tvPlayer, gen int, ctx context.Context, cancel context.CancelFunc, pl players, resume time.Duration, paused bool, err error) {
	t := a.tv
	if t == nil || t.player != tp || tp.loadGen != gen || ctx.Err() != nil {
		pl.close()
		cancel()
		return
	}
	tp.loading, tp.cancel, tp.status = false, nil, ""
	cancel()
	if err != nil {
		pl.close()
		if tp.live && tp.lineTries+1 < len(tp.channel.URLs) {
			tp.lineTries++
			tp.lineIdx = (tp.lineIdx + 1) % len(tp.channel.URLs)
			a.tvOpenStream(tp, 0)
			tp.status = fmt.Sprintf("线路 %d 不可用，正在切换线路 %d…", (tp.lineIdx+len(tp.channel.URLs)-1)%len(tp.channel.URLs)+1, tp.lineIdx+1)
			return
		}
		if a.tvTryTranscode(tp, resume) {
			return
		}
		if !tp.live && errors.Is(err, media.ErrNeedsExternalPlayer) {
			if _, ok := a.extPlayer(); ok && tp.ext != tvExtBuiltIn {
				tp.resume = max(0, resume)
				a.tvHandoff(tp, true)
				return
			}
			reason := strings.TrimPrefix(err.Error(), media.ErrNeedsExternalPlayer.Error()+": ")
			tp.errMsg = "内置播放器暂不支持此片源（" + reason + "），请点击「" + a.tvHandoffLabel() + "」使用外部播放器"
			return
		}
		if !tp.live && a.tvFallbackVOD(tp, resume) {
			return
		}
		tp.errMsg = "播放失败：" + tvErrorText(err)
		return
	}
	tp.pl = pl
	tp.errMsg, tp.finished, tp.lineTries = "", false, 0
	a.tvSyncMKVTracks(tp)
	tp.applySpeed(a.speedOf(modeTVBox))
	tp.lastAt, tp.resume = 0, 0
	tp.startAt, tp.startPending = max(0, resume), !tp.live
	if !a.tvApplyStart(tp, tp.duration()) && resume > 0 && !tp.live {
		tp.seekMedia(resume) // checked again once the duration is known
	}
	volumeNow.Store(a.loudness())
	if c := tp.cast; c != nil {
		tp.paused = true // the renderer plays it
		if !c.pending && c.src != tp.streamURL() {
			a.tvCastTo(tp, c.dev)
		}
		return
	}
	tp.paused = paused
	if tp.paused {
		tp.pauseMedia()
	} else {
		tp.playMedia(a.sound(modeTVBox))
	}
}

// tvApplyStart settles where a freshly opened VOD stream starts once dur is
// known: the saved position (again, if the player dropped the early seek),
// else past the intro, else from the top. It reports whether it ran.
func (a *app) tvApplyStart(tp *tvPlayer, dur time.Duration) bool {
	if !tp.startPending || dur <= 0 {
		return false
	}
	tp.startPending = false
	resume := tp.startAt
	if resume >= dur-time.Second { // finished last time: start over
		resume = 0
	}
	intro := tvSec(tp.skip.IntroSec)
	at := tp.at()
	if resume == 0 && tp.startAt > 0 {
		at = 0 // the early seek's position no longer counts
	}
	switch {
	case resume > 0:
		if at+3*time.Second < resume {
			tp.seekMedia(resume)
		}
	case intro > 0 && !tp.introDone && tp.cast == nil && dur > intro+15*time.Second && at < intro:
		tp.introDone = true
		a.tvSeek(tp, intro)
		a.toast = "已跳过片头 " + tvClock(intro)
	case tp.startAt > 0: // the early seek went to a finished position
		a.tvSeek(tp, 0)
	}
	return true
}

// tvSelectStream switches to another quality of the resolved episode,
// keeping the position.
func (a *app) tvSelectStream(tp *tvPlayer, idx int) {
	if tp == nil || tp.res == nil || idx < 0 || idx >= len(tp.res.Streams) || idx == tp.streamIdx {
		return
	}
	pos := tp.currentPos()
	tp.streamIdx = idx
	tp.resetContainerTracks()
	a.tvOpenStream(tp, pos)
}

// tvSyncMKVTracks reads audio and embedded subtitle tracks from an active MKV
// playback stream and auto-enables a Chinese, forced, or default embedded
// subtitle when no external or AI subtitle is active.
func (a *app) tvSyncMKVTracks(tp *tvPlayer) {
	prov := tp.trackProvider()
	if prov == nil || tp.live {
		tp.audioTracks, tp.audioTrackNum, tp.embedSubs, tp.embedSubNum = nil, 0, nil, 0
		return
	}
	audio, activeAudio, subs := prov.MKVTracks()
	tp.audioTracks = audio
	tp.audioTrackNum = activeAudio
	tp.embedSubs = subs
	if tp.embedSubNum != 0 && !slices.ContainsFunc(subs, func(s media.SubtitleTrack) bool { return s.TrackNum == tp.embedSubNum }) {
		tp.embedSubNum = 0
	}
	if len(subs) > 0 && tp.subIdx < 0 && !a.aiSub.manualOn && !tp.embedSubAuto {
		tp.embedSubAuto = true
		if pick := tvPickEmbeddedSubtitle(subs); pick != 0 {
			tp.embedSubNum = pick
		}
	}
}

// tvPickEmbeddedSubtitle prefers a Chinese embedded subtitle (default/forced
// first), else a forced or default track, else 0.
func tvPickEmbeddedSubtitle(subs []media.SubtitleTrack) uint64 {
	var zhDefault, zhFirst, forced, def uint64
	for _, s := range subs {
		l := strings.ToLower(s.Language + " " + s.Name + " " + s.Label)
		isZH := false
		for _, k := range []string{"zh", "chi", "zho", "chs", "cht", "中", "简", "繁"} {
			if strings.Contains(l, k) {
				isZH = true
				break
			}
		}
		if isZH {
			if zhFirst == 0 {
				zhFirst = s.TrackNum
			}
			if (s.Default || s.Forced) && zhDefault == 0 {
				zhDefault = s.TrackNum
			}
		}
		if s.Forced && forced == 0 {
			forced = s.TrackNum
		}
		if s.Default && def == 0 {
			def = s.TrackNum
		}
	}
	switch {
	case zhDefault != 0:
		return zhDefault
	case zhFirst != 0:
		return zhFirst
	case forced != 0:
		return forced
	case def != 0:
		return def
	default:
		return 0
	}
}

// tvSelectAudioTrack switches the active MKV audio track by reopening the
// current stream with AudioTrack set, preserving playback position and pause
// state.
func (a *app) tvSelectAudioTrack(tp *tvPlayer, trackNum uint64) {
	if tp == nil || tp.live || trackNum == 0 || trackNum == tp.audioTrackNum {
		return
	}
	pos := tp.currentPos()
	wasPaused := tp.paused
	tp.wantAudioNum = trackNum
	a.tvOpenStreamCore(tp, pos, wasPaused)
}

func (a *app) tvSelectEmbeddedSubtitle(tp *tvPlayer, trackNum uint64) {
	if tp == nil {
		return
	}
	a.tvLoadSubtitle(tp, -1)
	tp.embedSubNum = trackNum
	tp.embedSubAuto = true
}

// tvSwitchMovy4K plays the episode from the Movy 4K overseas upstream,
// looking up the title's TMDB / IMDb IDs first. The current picture keeps
// playing until a stream is found.
func (a *app) tvSwitchMovy4K(tp *tvPlayer) {
	a.tvFetchMovy4K(tp, false)
}

// tvFetchMovy4K is the switch's fetch core, shared with episode changes in
// 4K mode: those fall back to the site's stream when the episode is missing
// overseas instead of leaving a dead picture.
func (a *app) tvFetchMovy4K(tp *tvPlayer, episodeFallback bool) {
	t := a.tv
	if t == nil || tp == nil || tp.live || tp.movyLoading {
		return
	}
	extra := t.extra()
	if extra == nil {
		a.toast = "当前客户端不支持 4K 海外源"
		return
	}
	rawTitle, year, series, key := tp.title(), tp.year(), tp.series(), tp.stageKey()
	queryTitle, parsedSeason, parsedYear := tvbox.ParseVodTitle(rawTitle)
	if queryTitle == "" {
		queryTitle = rawTitle
	}
	if year == "" && parsedYear != "" {
		year = parsedYear
	}
	if parsedSeason > 0 {
		series = true
	}
	if tp.meta == nil {
		tp.meta = t.lookupTMDBHint(rawTitle, year, series)
	}
	tp.movyLoading = true
	tp.movyGen++
	gen := tp.movyGen
	meta := tp.meta
	tmdbKey := strings.TrimSpace(t.state.TMDBKey)
	node := tp.movyNode
	season, ep := tp.seasonEpisode()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*tvRequestTimeout)
		defer cancel()
		var tmdbID int
		var imdbID string
		if meta != nil {
			tmdbID, _ = strconv.Atoi(meta.TMDBID)
			imdbID = meta.IMDbID
		}
		var lookupErr error
		if tmdbID <= 0 {
			if m, err := extra.LookupEveryfilm(ctx, queryTitle, year, series); err == nil && m != nil {
				meta = m
				tmdbID, _ = strconv.Atoi(m.TMDBID)
				imdbID = m.IMDbID
			} else if err != nil {
				lookupErr = err
			}
		}
		if tmdbID <= 0 && tmdbKey != "" {
			if m, err := extra.LookupTMDB(ctx, tmdbKey, queryTitle, year, series); err == nil && m != nil {
				if meta == nil {
					meta = m
				} else {
					cp := *meta
					cp.TMDBID = tvFirst(cp.TMDBID, m.TMDBID)
					cp.OriginalTitle = tvFirst(cp.OriginalTitle, m.OriginalTitle)
					cp.Year = tvFirst(cp.Year, m.Year)
					meta = &cp
				}
				tmdbID, _ = strconv.Atoi(meta.TMDBID)
				imdbID = meta.IMDbID
				lookupErr = nil
			} else if err != nil {
				lookupErr = err
			}
		}
		var res *tvbox.MovyResult
		var err error
		if tmdbID <= 0 {
			if lookupErr != nil && !errors.Is(lookupErr, tvbox.ErrEveryfilmNotFound) && !errors.Is(lookupErr, tvbox.ErrTMDBNotFound) {
				err = fmt.Errorf("元数据查询失败（%s）", tvErrorText(lookupErr))
			} else {
				err = tvbox.ErrTMDBNotFound
			}
		} else {
			res, err = extra.FetchMovy4K(ctx, tmdbID, imdbID, queryTitle, year, series, node, season, ep)
		}
		a.post(func() {
			if a.tv != t || t.player != tp {
				return
			}
			if meta != nil && (tp.meta == nil || tp.meta.TMDBID == "") {
				tp.meta = meta
			}
			if tp.movyGen != gen || tp.stageKey() != key {
				return
			}
			tp.movyLoading = false
			if err != nil {
				if episodeFallback {
					a.toast = "本集没有 4K 海外源，已切回站内源"
					a.tvResolve(tp)
					return
				}
				a.toast = "4K 海外源匹配失败：" + tvErrorText(err)
				return
			}
			if !a.tvPlayMovy(tp, res) {
				if episodeFallback {
					a.toast = "本集没有 4K 海外源，已切回站内源"
					a.tvResolve(tp)
					return
				}
				a.toast = "没有找到「" + rawTitle + "」的 4K 海外源"
			}
		})
	}()
}

// tvBackToSiteSource leaves the 4K stream for the site's one, picking the
// picture up where it was.
func (a *app) tvBackToSiteSource(tp *tvPlayer) {
	if tp == nil || !tp.movy4K || tp.movyLoading {
		return
	}
	pos := tp.currentPos()
	a.tvPlayEpisodeCore(tp, tp.routeIdx, tp.epIdx, pos, false)
	a.toast = "已切回站内源"
}

// tvPlayMovy opens res in place of the site's stream at the same position,
// with its qualities in 画质 and its subtitles in 字幕. It reports false when
// res has nothing playable.
func (a *app) tvPlayMovy(tp *tvPlayer, res *tvbox.MovyResult) bool {
	if res == nil {
		return false
	}
	var streams []tvbox.PlayStream
	var first tvbox.MovyStream
	for _, s := range res.Streams {
		if s.URL == "" {
			continue
		}
		if len(streams) == 0 {
			first = s
		}
		label := s.Quality
		if label == "" && s.Height > 0 {
			label = fmt.Sprintf("%dp", s.Height)
		}
		streams = append(streams, tvbox.PlayStream{Label: label, URL: s.URL})
	}
	if len(streams) == 0 {
		return false
	}
	pos := tp.currentPos()
	if tp.cancel != nil { // a resolve still in flight would replace this stream
		tp.cancel()
	}
	tp.loadGen++
	tp.res = &tvbox.PlayResult{URL: first.URL, Streams: streams, Headers: first.Headers, Subs: res.Subs}
	tp.streamIdx = 0
	tp.movy4K = true
	tp.movyNodeUsed = tvFirst(res.Provider, first.Provider)
	tp.resetContainerTracks()
	a.tvLoadSubtitle(tp, onOff(len(res.Subs) > 0, tvPickSubtitle(res.Subs), -1))
	a.tvOpenStream(tp, pos)
	a.toast = "已切换 4K 海外源（" + tvJoin(tvFirst(res.Provider, first.Provider), tvFirst(streams[0].Label, "原画")) + "）"
	return true
}

// tvSearchOnlineSubs looks up subtitles for the episode on the open web and
// adds the new ones to the 字幕 menu.
func (a *app) tvSearchOnlineSubs(tp *tvPlayer) {
	t := a.tv
	if t == nil || tp == nil || tp.live || tp.onlineSubLoading {
		return
	}
	extra := t.extra()
	if extra == nil {
		a.toast = "当前客户端不支持在线字幕"
		return
	}
	if tp.meta == nil {
		tp.meta = t.lookupTMDBHint(tp.title(), tp.year(), tp.series())
	}
	q := tvbox.OnlineSubQuery{
		Title:   tp.title(),
		Year:    tp.year(),
		IsTV:    tp.series(),
		TMDBKey: strings.TrimSpace(t.state.TMDBKey),
	}
	if q.IsTV {
		q.Season, q.Episode = tp.seasonEpisode()
	}
	if m := tp.meta; m != nil {
		q.TMDBID, q.IMDbID = m.TMDBID, m.IMDbID
	}
	tp.onlineSubLoading = true
	key := tp.stageKey()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), tvRequestTimeout)
		subs, err := extra.SearchOnlineSubtitles(ctx, q)
		cancel()
		a.post(func() {
			if a.tv != t || t.player != tp {
				return
			}
			tp.onlineSubLoading = false
			if tp.stageKey() != key {
				return
			}
			if err != nil {
				a.toast = "在线字幕搜索失败：" + tvErrorText(err)
				return
			}
			if tp.res == nil {
				tp.res = &tvbox.PlayResult{}
			}
			if tp.onlineSubs == nil {
				tp.onlineSubs = make(map[string]bool)
			}
			seen := make(map[string]bool, len(tp.res.Subs))
			for _, s := range tp.res.Subs {
				seen[s.URL] = true
			}
			added := 0
			for _, s := range subs {
				if s.URL == "" || seen[s.URL] {
					continue
				}
				seen[s.URL], tp.onlineSubs[s.URL] = true, true
				tp.res.Subs = append(tp.res.Subs, s)
				added++
			}
			a.toast = onOff(added > 0, fmt.Sprintf("找到 %d 条在线字幕，在字幕菜单里选择", added), "没有找到新的在线字幕")
		})
	}()
}

func (a *app) tvAfterPanLogin(tp *tvPlayer) {
	if tp != nil && tp.pendingRoute != "" {
		a.tvLoadDetail(tp)
	} else if tp.failed() {
		a.tvRetry(tp)
	}
}

func (a *app) tvRetry(tp *tvPlayer) {
	switch {
	case tp.live:
		tp.lineTries = 0
		a.tvOpenStream(tp, 0)
	case !tp.detailLoaded:
		a.tvLoadDetail(tp)
	default:
		a.tvPlayEpisode(tp.routeIdx, max(0, tp.epIdx), tp.resume)
	}
}

func (a *app) tvToggleFavorite(tp *tvPlayer) {
	t := a.tv
	if t == nil || t.store == nil || tp == nil || tp.live {
		return
	}
	on, err := t.store.ToggleFavorite(tvbox.FavoriteEntry{
		SiteKey:  tp.site.Key,
		SiteName: tp.site.Name,
		VodID:    tp.vod.ID,
		Title:    tp.title(),
		CoverURL: tp.vod.CoverURL,
		Remarks:  tp.vod.Remarks,
		AddedAt:  time.Now(),
	})
	if err != nil {
		a.toast = "收藏失败：" + err.Error()
		return
	}
	tp.favorite = on
	a.toast = onOff(on, "已加入收藏", "已取消收藏")
}

// --- Live ---

// tvOpenLive plays ch from its first line, on a 直播 page over the current one.
func (a *app) tvOpenLive(ch tvbox.LiveChannel) {
	a.ensureTV()
	if len(ch.URLs) == 0 {
		a.toast = "这个频道没有可用线路"
		return
	}
	tp := &tvPlayer{live: true, channel: ch, subIdx: -1}
	a.tvPushPlayer(&tvPage{kind: tvPageLive, title: ch.Name}, tp)
	a.tvOpenStream(tp, 0)
}

func (a *app) tvSelectLine(tp *tvPlayer, idx int) {
	if tp == nil || !tp.live || idx < 0 || idx >= len(tp.channel.URLs) || idx == tp.lineIdx {
		return
	}
	tp.lineIdx, tp.lineTries = idx, 0
	a.tvOpenStream(tp, 0)
}

// --- Subtitles ---

// tvPickSubtitle prefers a Chinese track, else the first.
func tvPickSubtitle(subs []tvbox.SubtitleTrack) int {
	for i, s := range subs {
		l := strings.ToLower(s.Lang + " " + s.Name)
		for _, k := range []string{"zh", "chi", "chs", "cht", "中", "简", "繁"} {
			if strings.Contains(l, k) {
				return i
			}
		}
	}
	return 0
}

func (a *app) tvLoadSubtitle(tp *tvPlayer, idx int) {
	t := a.tv
	tp.subGen++
	tp.cues, tp.subLoading = nil, false
	tp.cueIndex = tvbox.SubtitleIndex{}
	tp.embedSubNum = 0
	if t == nil || t.svc == nil || tp.res == nil || idx < 0 || idx >= len(tp.res.Subs) {
		tp.subIdx = -1
		return
	}
	tp.subIdx, tp.subLoading, tp.embedSubAuto = idx, true, true
	gen, svc, track, hdrs := tp.subGen, t.svc, tp.res.Subs[idx], tp.res.Headers
	if tp.onlineSubs[track.URL] { // the stream's cookies and tokens stay with its host
		hdrs = nil
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), tvRequestTimeout)
		cues, err := svc.FetchSubtitle(ctx, track, hdrs)
		index := tvbox.IndexSubtitles(cues)
		cancel()
		a.post(func() {
			if a.tv != t || tp.subGen != gen {
				return
			}
			tp.subLoading = false
			if err != nil {
				a.toast = "字幕加载失败：" + err.Error()
				return
			}
			tp.cues, tp.cueIndex = cues, index
		})
	}()
}

func tvSubtitleLabel(s tvbox.SubtitleTrack, idx int) string {
	return tvFirst(s.Name, s.Lang, fmt.Sprintf("字幕 %d", idx+1))
}

var tvBreakDots = strings.NewReplacer(".", ".\u200b", "_", "_\u200b")

// tvSubChoice is subtitle i in the menu, named name, the nth of that name:
// its language and source, and under them the release it was made for,
// which tells one language's tracks apart. tvbox names an online track
// "语言 · release · source".

// --- External player handoff ---

func (a *app) tvHandoffLabel() string {
	if p, ok := a.extPlayer(); ok {
		return "用 " + p.Name + " 打开"
	}
	return "外部播放"
}

// tvHandoff opens tp's stream in the player 设置 → 通用 chose, through the
// loopback proxy when the stream needs headers. By hand it pauses the
// built-in player, and without an external one copies the address. When auto
// (默认使用外部播放器打开) the episode belongs to the external player: the
// built-in one stays closed, and a missing or failing external player falls
// back to it.
func (a *app) tvHandoff(tp *tvPlayer, auto bool) {
	t := a.tv
	if t == nil || tp == nil {
		return
	}
	src := tp.streamURL()
	if src == "" {
		a.toast = "还没有可交给外部播放器的地址"
		return
	}
	player, ok := a.extPlayer()
	if !ok {
		if auto {
			a.toast = "没有找到外部播放器，已改用内置播放器"
			a.tvUseBuiltIn(tp)
			return
		}
		_ = copyText(src)
		a.toast = "没有找到 IINA / mpv / PotPlayer / VLC，已复制播放地址"
		return
	}
	if auto {
		tp.releasePlayer()
		tp.loading, tp.errMsg, tp.status = true, "", "正在交给 "+player.Name+"…"
	}
	gen, res := tp.loadGen, tp.res
	headers := tp.headers()
	title := tp.title()
	if ep, ok := tp.episode(); ok && !tp.live {
		title = tvJoin(title, ep.Name)
	}
	vod := !tp.live
	filterAds := vod && t.state.AdsFiltered()
	client := onOff(tp.live, t.svc.LiveMediaClient(), t.svc.MediaClient())
	launch := a.launchExternalPlayer
	if launch == nil {
		launch = tvbox.LaunchExternalPlayer
	}
	t.releaseExtProxy()
	a.toast = "正在交给 " + player.Name + "…"
	go func() {
		target, release := src, func() {}
		if len(headers) > 0 && (strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://")) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			u, rel, err := media.ExposeProxy(ctx, src, media.StreamOptions{Headers: headers, Client: client, FilterAds: filterAds}, vod)
			cancel()
			if err == nil {
				target, release, headers = u, rel, nil
			}
		}
		err := launch(player, target, title, headers)
		a.post(func() {
			current := a.tv == t && t.player == tp && tp.loadGen == gen
			if err != nil {
				release()
				a.toast = "外部播放器启动失败：" + err.Error()
				if auto && current {
					a.toast += "，已改用内置播放器"
					a.tvUseBuiltIn(tp)
				}
				return
			}
			if a.tv != t {
				release()
				return
			}
			t.releaseExtProxy()
			t.extProxyRelease = release
			if !auto && current && tp.pl.vp != nil && !tp.paused {
				tp.paused = true
				a.tvCheckpoint(true)
				tp.pauseMedia()
			}
			a.toast = "已用 " + player.Name + " 打开"
			// Leaving MyTV mid-launch bumps loadGen, but the player did open this
			// address, so the episode is still marked handed and not relaunched.
			if auto && t.player == tp && tp.res == res && tp.ext != tvExtBuiltIn {
				if current {
					tp.loading, tp.status = false, ""
				}
				tp.ext, tp.extName = tvExtHanded, player.Name
				a.tvCheckpoint(true)
			}
		})
	}()
}

// tvUseBuiltIn plays the episode in the built-in player from where it was,
// overriding 默认使用外部播放器打开 until the next episode.
func (a *app) tvUseBuiltIn(tp *tvPlayer) {
	tp.ext, tp.extName = tvExtBuiltIn, ""
	a.tvOpenStream(tp, tp.resume)
}

// --- Tick ---

func (a *app) tvTick(tp *tvPlayer, at, dur time.Duration) {
	t := a.tv
	if t == nil || tp.pl.vp == nil {
		return
	}
	if tp.seeking {
		if tp.isSeeking() {
			return
		}
		tp.seeking = false
		tp.lastAt = at
		return
	}
	if tp.live || a.tvApplyStart(tp, dur) {
		return
	}
	if tp.paused || tp.finished {
		return
	}
	outro := tvSec(tp.skip.OutroSec)
	skipOutro := outro > 0 && dur > outro+30*time.Second && at >= dur-outro && tp.epIdx+1 < len(tp.episodes())
	if skipOutro || tp.ended(at, dur) {
		tp.finished = true
		a.tvCheckpoint(true)
		if tp.epIdx+1 < len(tp.episodes()) {
			if skipOutro {
				a.toast = "已跳过片尾，播放下一集"
			}
			gen := tp.loadGen
			a.post(func() {
				if a.tv != t || t.player != tp || tp.loadGen != gen || !tp.finished {
					return
				}
				if next := tp.epIdx + 1; next < len(tp.episodes()) {
					a.tvPlayEpisode(tp.routeIdx, next, 0)
				} else {
					tp.paused = true
					tp.pauseMedia()
				}
			})
		} else {
			tp.paused = true
			tp.pauseMedia()
		}
		return
	}
	tp.lastAt, tp.resume = at, at
	a.tvCheckpoint(false)
}

// --- Views ---

// tvSubtitleOverlay draws the external or container-embedded subtitle cue at at.
func (a *app) tvSubtitleOverlay(c *ui.Context, tp *tvPlayer, at time.Duration, bottom, stageH float32) {
	if a.clear {
		return
	}
	text := tp.activeSubtitle(at)
	if text == "" {
		return
	}
	ui.Row(c.Key("tv-subtitle-layer")).Absolute().Left(48).Right(48).Bottom(bottom).
		Justify(ui.Center).AlignItems(ui.End).PassThrough().ZIndex(6).Children(func() {
		size := a.subtitleFont(stageH)
		ui.Box(c.Key("tv-subtitle-pill")).MaxWidth(size*44).Padding(size*0.36, size*0.82).Radius(10).
			Background(ui.RGBA(0, 0, 0, 0.62)).PassThrough().Children(func() {
			ui.Text(c, tl(text)).FontSize(size).FontWeight(600).TextColor(white).MaxLines(3).TextAlign(ui.Center).PassThrough()
		})
	})
}

func (a *app) tvStageStatus(c *ui.Context, tp *tvPlayer) {
	errMsg := tp.errMsg
	var codecInfo hg.ErrorInfo
	if errMsg == "" && tp.pl.vp != nil && tp.pl.vp.Err() != nil && !errors.Is(tp.pl.vp.Err(), io.EOF) {
		errMsg = "播放失败：" + tp.pl.vp.Err().Error()
		if codecInfo = hg.ClassifyError(tp.pl.vp.Err()); codecInfo.CanInstallCodec {
			msg := "Windows 缺少这个视频的解码器，多半是 HEVC(H.265)。点「一键安装」装上微软官方免费的 HEVC 视频扩展，装好会自动重新播放"
			if codecInfo.CodecUnlicensed {
				msg = codecInfo.Message
			}
			errMsg = a.hevcFixMessage(msg, codecInfo.Code)
		}
	}
	if errMsg == "" && tp.detailErr != "" {
		errMsg = tp.detailErr
	}
	shown := errMsg
	if shown != "" && tp.pl.vp != nil && tp.pl.vp.Err() != nil { // the cause, which the HEVC offer's words replace
		shown = tp.pl.vp.Err().Error()
	}
	tp.pl.logShown("tvbox", tp.vod.Title, shown)
	if errMsg != "" {
		ui.Column(c.Key("tv-player-err")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Padding(24).Gap(14).
			Background(ui.RGBA(0, 0, 0, 0.7)).ZIndex(14).Children(func() {
			ui.Text(c, tl(errMsg)).FontSize(13.5).TextColor(white).MaxLines(4).TextAlign(ui.Center).MaxWidth(520)
			if tp.qrApp != "" {
				ui.Text(c, tl("这个片源要先登录网盘：点「重新扫码」，用"+tvScanApp(tp.qrApp)+" 扫一扫，登录后关掉弹窗就会重新播放")).
					FontSize(12.5).TextColor(white.Alpha(0.75)).MaxLines(3).TextAlign(ui.Center).MaxWidth(520)
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if tp.qrApp != "" {
					// 饭太硬's spider shows its code once per engine run when playing; its
					// config center's login list gives a fresh one any time.
					busy := a.tv.netdiskBusy
					if tvPrimaryButton(c, "tv-err-rescan", onOff(busy, "打开中…", "重新扫码"), 32) && !busy {
						if _, ok := tvConfigCenterSite(a.tv); ok {
							a.tvOpenNetdiskLogin(tp.qrApp, tp)
						} else {
							a.tvRetry(tp)
						}
					}
				} else if a.tv != nil && a.tv.quarkAuth() != nil {
					prov := tvDetectPanProvider(errMsg)
					relogin := tvNeedsPanRelogin(errMsg)
					switch {
					case prov == "config":
						if tvPrimaryButton(c, "tv-err-pan-cfg", "打开内置配置中心", 32) {
							a.tvOpenPanConfigOrInteractive(tvDetectPanApp(errMsg), tp)
						}
					case prov != "" && relogin:
						p := tvPanProviderByID(prov)
						if tvPrimaryButton(c, "tv-err-pan-relogin", "切换"+p.name+"账号", 32) {
							a.tvResetAndOpenPanLogin(prov)
						}
					case prov != "":
						p := tvPanProviderByID(prov)
						if tvPrimaryButton(c, "tv-err-pan", "登录"+p.name, 32) {
							a.tvOpenPanLogin(prov)
						}
					case tvNeedsNetdiskLogin(errMsg):
						if tvPrimaryButton(c, "tv-err-pan-cfg", "打开内置配置中心", 32) {
							a.tvOpenPanConfigOrInteractive(tvDetectPanApp(errMsg), tp)
						}
					}
				}
				if codecInfo.CanInstallCodec {
					a.hevcFixButtons(c, "tv", codecInfo, func() { a.tvRetry(tp) })
				}
				if tp.streamURL() != "" && tvPrimaryButton(c, "tv-err-ext", a.tvHandoffLabel(), 32) {
					a.tvHandoff(tp, false)
				}
				if ui.Button(c.Key("tv-err-retry"), tl("重试")).Clicked() {
					a.tvRetry(tp)
				}
			})
		})
		return
	}
	if tp.ext == tvExtHanded && tp.pl.vp == nil && !tp.loading {
		ui.Column(c.Key("tv-ext-handed")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Padding(24).Gap(14).
			Background(ui.RGBA(0, 0, 0, 0.6)).ZIndex(14).Children(func() {
			ui.Text(c, tl("已交由 "+tp.extName+" 打开")).FontSize(15).FontWeight(600).TextColor(white)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if tvPrimaryButton(c, "tv-ext-builtin", "改用内置播放器", 32) {
					a.tvUseBuiltIn(tp)
				}
				if ui.Button(c.Key("tv-ext-again"), tl("重新外部打开")).Clicked() {
					a.tvHandoff(tp, true)
				}
			})
		})
		return
	}
	if tp.seekWait.spinning(c, tp.pl.vp != nil && !tp.paused && !tp.finished, tp.currentPos()) {
		seekSpinner(c, "tv-seek-wait")
	}
	if tp.loading || tp.detailLoading {
		ui.Column(c.Key("tv-player-loading")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().ZIndex(13).Children(func() {
			ui.Row(c).Padding(10, 16).Radius(10).Background(ui.RGBA(0, 0, 0, 0.62)).PassThrough().Children(func() {
				ui.Text(c, tl(tvFirst(tp.status, "正在载入影片详情…"))).FontSize(13).TextColor(white).PassThrough()
			})
		})
	}
}

// --- 片头 / 片尾 ---

func tvSec(n int) time.Duration { return time.Duration(n) * time.Second }

// tvClock is m:ss, as in 「已跳过片头 1:30」.
func tvClock(d time.Duration) string {
	s := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// --- DLNA 投屏 ---

// tvCastBackend is how MyTV reaches LAN renderers; tests swap it.
type tvCastBackend struct {
	discover func(context.Context) ([]tvbox.CastDevice, error)
	play     func(ctx context.Context, dev tvbox.CastDevice, mediaURL, title string) error
	stop     func(context.Context, tvbox.CastDevice) error
	expose   func(ctx context.Context, src string, opts media.StreamOptions, vod bool, host string) (string, func(), error)
}

var tvCastDefault = tvCastBackend{
	discover: tvbox.DiscoverCastDevices,
	play:     tvbox.CastPlay,
	stop:     tvbox.CastStop,
	expose:   media.ExposeLANProxy,
}

// tvCast is a player's DLNA session: the renderer, the stream it was sent
// (another one means sending again), and the LAN proxy serving it.
type tvCast struct {
	dev     tvbox.CastDevice
	src     string
	release func()
	pending bool // proxy + CastPlay in flight
	gen     int
}

func (c *tvCast) releaseProxy() {
	if c != nil && c.release != nil {
		c.release()
		c.release = nil
	}
}

// tvCastScan looks for renderers on the LAN, keeping the last list meanwhile.

// tvCastTo sends tp's stream to dev through a LAN proxy (headers, ad
// filtering) and pauses the built-in player.
func (a *app) tvCastTo(tp *tvPlayer, dev tvbox.CastDevice) {
	t := a.tv
	if t == nil || tp == nil {
		return
	}
	src := tp.streamURL()
	if src == "" {
		a.toast = "还没有可投屏的地址"
		return
	}
	gen := 1
	if prev := tp.cast; prev != nil {
		prev.releaseProxy()
		gen = prev.gen + 1
	}
	tp.cast = &tvCast{dev: dev, src: src, pending: true, gen: gen}
	if tp.pl.vp != nil && !tp.paused {
		tp.paused = true
		a.tvCheckpoint(true)
		tp.pauseMedia()
	}
	title := tp.title()
	if ep, ok := tp.episode(); ok && !tp.live {
		title = tvJoin(title, ep.Name)
	}
	vod := !tp.live
	opts := media.StreamOptions{Headers: tp.headers(), FilterAds: vod && t.state.AdsFiltered()}
	if t.svc != nil {
		opts.Client = onOff(tp.live, t.svc.LiveMediaClient(), t.svc.MediaClient())
	}
	be := t.castBackend
	a.toast = "正在投屏到 " + dev.Name + "…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		target, release := src, func() {}
		if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
			if u, rel, err := be.expose(ctx, src, opts, vod, dev.Host); err == nil {
				target, release = u, rel
			}
		}
		err := be.play(ctx, dev, target, title)
		a.post(func() {
			if a.tv != t || t.player != tp || tp.cast == nil || tp.cast.gen != gen {
				release()
				return
			}
			tp.cast.pending = false
			if err != nil {
				release()
				tp.cast = nil
				a.toast = "投屏失败：" + err.Error()
				return
			}
			tp.cast.release = release
			a.toast = "已投屏到 " + dev.Name
		})
	}()
}

// tvCastStop ends tp's DLNA session: frees the LAN proxy and tells the
// renderer to stop.
func (a *app) tvCastStop(tp *tvPlayer) {
	if tp == nil || tp.cast == nil || a.tv == nil {
		return
	}
	c := tp.cast
	tp.cast = nil
	c.releaseProxy()
	stop := a.tv.castBackend.stop
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = stop(ctx, c.dev)
		cancel()
	}()
}

// streamLabels is tp's lines while live, else its definitions, and which
// plays; none where it has one or fewer.
func (tp *tvPlayer) streamLabels() (labels []string, cur int) {
	switch {
	case tp.live && len(tp.channel.URLs) > 1:
		for i := range tp.channel.URLs {
			labels = append(labels, fmt.Sprintf("线路 %d", i+1))
		}
		cur = tp.lineIdx
	case !tp.live && tp.res != nil && len(tp.res.Streams) > 1:
		for i, s := range tp.res.Streams {
			labels = append(labels, tvFirst(s.Label, fmt.Sprintf("画质 %d", i+1)))
		}
		cur = tp.streamIdx
	default:
		return nil, 0
	}
	if cur < 0 || cur >= len(labels) {
		cur = 0
	}
	return labels, cur
}

// tvPickStream plays line or definition i of tp, as streamLabels lists them.
func (a *app) tvPickStream(tp *tvPlayer, i int) {
	if tp.live {
		a.tvSelectLine(tp, i)
	} else {
		a.tvSelectStream(tp, i)
	}
}

// tvStreamMenu picks a quality of the episode, or a live line.

func (tp *tvPlayer) aiSubKey() string {
	if tp == nil {
		return ""
	}
	if tp.live {
		return "tvlive:" + tvFirst(tp.channel.Name, tp.streamURL())
	}
	return fmt.Sprintf("tv:%s:%d:%d", tvFirst(tp.vod.ID, tp.detail.Vod.ID, tp.title()), tp.routeIdx, tp.vodEpisodeIndex())
}

func (tp *tvPlayer) aiSubSource() aisub.StreamSource {
	if tp == nil {
		return aisub.StreamSource{}
	}
	return aisub.StreamSource{
		Key:      tp.aiSubKey(),
		URL:      tp.streamURL(),
		Headers:  tp.headers(),
		Live:     tp.live,
		Duration: tp.duration(),
		Media:    tp.pl.live,
	}
}

// --- Right drawer ---

// tvAltSources is the 片源 row: the same title elsewhere, one click away.

// tvMovyRow is the 4K 海外源 switch above 片源 and 线路.

// tvMovyNodePicker chooses the upstream server: 自动 races the nodes in
// priority order, a pinned node is tried alone — the reference client's
// manual server pick. Repicking mid-4K reopens the stream where it was.

// movyOf names the node serving the current 4K picture, or "" off it.

// tvEpisodesBody scrolls 源类型, 片源, 线路 and 选集 as one column, so a long
// 片源 list in a short window pushes 线路 and the episodes down instead of
// squeezing them out of sight (#826).

var (
	tvEpSizePrefixRe = regexp.MustCompile(`^\s*[\[【]\s*\d+(?:\.\d+)?\s*(?:TB|GB|MB|KB|T|G|M|K)\s*[\]】]\s*`)
	tvEpTrailTagRe   = regexp.MustCompile(`\s*【[^】]*】\s*$`)
	tvEpExtRe        = regexp.MustCompile(`(?i)\.(?:mp4|mkv|avi|ts|mov|flv|wmv|rmvb|webm|m4v|iso|mp3|zip)$`)
	tvEpCopySuffixRe = regexp.MustCompile(`\s*[(（]\d+[)）]\s*$`)
	tvEpTechNoiseRe  = regexp.MustCompile(`(?i)(?:^|[.\s_\-])(?:2160p|1080p|720p|480p|4k|8k|uhd|hdr\d*|dv|dolby|web-?dl|webrip|bluray|bdrip|remux|hevc|h\.?26[45]|x26[45]|aac|ac3|eac3|dts|ddp[\d.]*|atmos|flac|10bit|60fps|hq)(?:$|[.\s_\-])`)
	tvEpSeasonEpRe   = regexp.MustCompile(`(?i)(?:^|[.\s_\-\[(])S(\d{1,2})E(\d{1,4})(?:$|[.\s_\-\])])`)
	tvEpShortEpRe    = regexp.MustCompile(`(?i)^(?:EP?|第)\s*(\d{1,4})(?:\s*集)?(?:$|[.\s_\-])`)
	tvEpLeadNumRe    = regexp.MustCompile(`^(\d{1,4})(?:$|[.\s_\-])`)
)

// tvEpisodeLabels builds concise episode button labels: strips netdisk size
// prefixes ("[247.2MB]"), trailing source tags ("【W-无上神帝】"), file
// extensions, and release-filename tech noise, extracts clean episode numbers
// (e.g. "S01E505" -> "E505"), strips shared show-title prefixes, and
// disambiguates duplicate episode labels while preserving real episode titles.

func tvTag(c *ui.Context, s string, color ui.Color) {
	ui.Row(c).Height(22).PaddingX(8).Radius(6).AlignItems(ui.Center).Background(pal.pillBg).Border(1, pal.pillBorder).Children(func() {
		ui.Text(c, tl(s)).FontSize(11.5).FontWeight(500).TextColor(color).SingleLine().MaxWidth(260)
	})
}

// tvLiveDrawerBody lists the live groups and channels beside the live player.

// tvPrimaryButton is a filled accent button.
func tvPrimaryButton(c *ui.Context, key, label string, h float32) bool {
	b := ui.ButtonBase(c.Key(key)).Height(h).PaddingX(14).Radius(h / 2).Center().FocusRing(false).Label(tl(label))
	b.Background(onOff(b.Hovered(), pal.accent.Alpha(0.86), pal.accent)).Children(func() {
		ui.Text(c, tl(label)).FontSize(12.5).FontWeight(600).TextColor(white).SingleLine()
	})
	return b.Clicked()
}

func tvCleanEpisodeRaw(raw string) string {
	s := strings.TrimSpace(raw)
	s = tvEpSizePrefixRe.ReplaceAllString(s, "")
	s = tvEpTrailTagRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	hadExt := tvEpExtRe.MatchString(s)
	s = tvEpExtRe.ReplaceAllString(s, "")
	if hadExt {
		s = tvEpCopySuffixRe.ReplaceAllString(s, "")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return raw
	}
	return s
}
