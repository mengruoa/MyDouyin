package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/aisub"
	"douyin/internal/bili"
	"douyin/internal/hub"
	"douyin/internal/media"
	"douyin/internal/yt"
)

const (
	ytDrawerTabComments  = 0
	ytDrawerTabChapters  = 1
	ytDrawerTabRelated   = 2
	ytDrawerTabPlaylist  = 3
	ytHoverPrefetchDelay = 180 * time.Millisecond
	ytPrefetchTTL        = 60 * time.Second
	ytPrefetchMaxEntries = 4
	ytCheckpointInterval = 15 * time.Second
)

type ytPrefetchEntry struct {
	done    chan struct{}
	ws      *yt.WatchSession
	err     error
	readyAt time.Time
}

type ytWatchPrefetch struct {
	// UI-thread only.
	hoverID    string
	hoverSince time.Time
	lastSeenAt time.Time
	activeID   string
	activeStop context.CancelFunc

	mu      sync.Mutex
	entries map[string]*ytPrefetchEntry
	order   []string
}

func (p *ytWatchPrefetch) removeOrderLocked(videoID string) {
	for i, id := range p.order {
		if id == videoID {
			p.order = append(p.order[:i], p.order[i+1:]...)
			return
		}
	}
}

func (p *ytWatchPrefetch) close() {
	if p.activeStop != nil {
		p.activeStop()
		p.activeStop = nil
	}
	p.hoverID = ""
	p.activeID = ""
	p.mu.Lock()
	clear(p.entries)
	p.order = nil
	p.mu.Unlock()
}

func (p *ytWatchPrefetch) hasFresh(videoID string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.entries[videoID]
	if !ok {
		return false
	}
	select {
	case <-e.done:
		return e.err == nil && e.ws != nil && now.Sub(e.readyAt) < ytPrefetchTTL
	default:
		return true
	}
}

func (p *ytWatchPrefetch) putInFlight(videoID string) *ytPrefetchEntry {
	e := &ytPrefetchEntry{done: make(chan struct{})}
	p.mu.Lock()
	if p.entries == nil {
		p.entries = make(map[string]*ytPrefetchEntry, ytPrefetchMaxEntries)
	}
	if _, exists := p.entries[videoID]; !exists {
		if len(p.order) >= ytPrefetchMaxEntries {
			evict := p.order[0]
			p.order = p.order[1:]
			delete(p.entries, evict)
		}
		p.order = append(p.order, videoID)
	}
	p.entries[videoID] = e
	p.mu.Unlock()
	return e
}

func (p *ytWatchPrefetch) deleteIf(videoID string, target *ytPrefetchEntry) {
	p.mu.Lock()
	if p.entries[videoID] == target {
		delete(p.entries, videoID)
		p.removeOrderLocked(videoID)
	}
	p.mu.Unlock()
}

// Consumes the entry so retries always fetch fresh state.
func (p *ytWatchPrefetch) take(ctx context.Context, videoID string) (*yt.WatchSession, bool) {
	p.mu.Lock()
	e, ok := p.entries[videoID]
	if ok {
		delete(p.entries, videoID)
		p.removeOrderLocked(videoID)
	}
	p.mu.Unlock()
	if !ok || e == nil {
		return nil, false
	}
	select {
	case <-e.done:
	case <-ctx.Done():
		return nil, false
	}
	if e.err != nil || e.ws == nil || time.Since(e.readyAt) >= ytPrefetchTTL {
		return nil, false
	}
	return e.ws, true
}

func ytPreconnectMedia(ctx context.Context, svc yt.Service, rawURL string) {
	if svc == nil || rawURL == "" {
		return
	}
	client := svc.MediaClient()
	if client == nil {
		return
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, u.Scheme+"://"+u.Host+"/generate_204", nil)
	if err != nil {
		return
	}
	for k, v := range svc.MediaHeaders() {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
}

func (a *app) ytNoteCardHover(c *ui.Context, v yt.Video) {
	y := a.yt
	if y == nil || y.svc == nil || v.ID == "" || v.IsLive || !y.svc.FastWatchReady() {
		return
	}
	if y.player != nil && y.player.video.ID == v.ID {
		return
	}
	now := c.Now()
	p := &y.prefetch
	if p.hoverID != v.ID || now.Sub(p.lastSeenAt) > ytHoverPrefetchDelay+120*time.Millisecond {
		p.hoverID = v.ID
		p.hoverSince = now
	}
	p.lastSeenAt = now
	elapsed := now.Sub(p.hoverSince)
	if elapsed < ytHoverPrefetchDelay {
		c.After(ytHoverPrefetchDelay - elapsed)
		return
	}
	if p.hasFresh(v.ID, now) {
		return
	}
	if p.activeStop != nil && p.activeID != v.ID {
		p.activeStop()
		p.activeStop = nil
	}
	pctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	p.activeID = v.ID
	p.activeStop = cancel
	entry := p.putInFlight(v.ID)
	svc := y.svc
	vid := v.ID
	go func() {
		ws, err := svc.Watch(pctx, vid)
		if err != nil || ws == nil || ws.PlayabilityErr != "" {
			entry.err = err
			if err == nil {
				entry.err = errors.New("unplayable")
			}
			close(entry.done)
			p.deleteIf(vid, entry)
			cancel()
			return
		}
		entry.ws = ws
		entry.readyAt = time.Now()
		close(entry.done)
		if ws.ServerABRURL != "" {
			ytPreconnectMedia(pctx, svc, ws.ServerABRURL)
		}
		cancel()
	}()
}

type ytReplyThread struct {
	open    bool
	items   []yt.Comment
	seen    map[string]bool
	cont    string
	hasMore bool
	loaded  bool
	loading bool
	err     string
	gen     int
}

type ytCommentFeed struct {
	token   string
	items   []yt.Comment
	seen    map[string]bool
	total   string
	cont    string
	hasMore bool
	loaded  bool
	loading bool
	err     string
	gen     int
	threads map[string]*ytReplyThread
	list    ui.ListState
}

func newYTCommentFeed() *ytCommentFeed {
	return &ytCommentFeed{
		seen:    map[string]bool{},
		threads: map[string]*ytReplyThread{},
	}
}

func (f *ytCommentFeed) appendUnique(items []yt.Comment) int {
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	added := 0
	for _, it := range items {
		if it.ID != "" {
			if f.seen[it.ID] {
				continue
			}
			f.seen[it.ID] = true
		}
		f.items = append(f.items, it)
		added++
	}
	return added
}

type ytPlayer struct {
	video   yt.Video
	session *yt.WatchSession
	detail  yt.VideoDetail

	wantHeight int  // 0 = auto
	streamItag int  // eligible for an SDR retry if nonzero
	streamAV1  bool // what plays is AV1, played again in H.264 should it fail before a picture
	curHeight  int
	curFPS     int
	heights    []int
	av1Heights []int // the heights the video has that need AV1, which this system does not decode

	pl       players
	stream   extStream // what pl plays, as 外部播放 hands it over
	loading  bool
	status   string
	cancel   context.CancelFunc
	loadGen  int
	errMsg   string
	errHint  string
	signIn   bool // the error is YouTube wanting a sign-in
	paused   bool
	resume   time.Duration
	lastAt   time.Duration
	seekTo   time.Duration
	seeking  bool
	seekWait seekWait
	finished bool
	dragging bool
	dragAt   float32

	// adWait is how long YouTube holds the video back for the declined
	// pre-roll ad, which the loading cover counts down from the frame
	// adWaitFrom it first shows (#129).
	adWait     time.Duration
	adWaitFrom time.Time

	hud hgStageHUD

	audioTracks      []yt.AudioTrack
	wantAudioTrackID string
	curAudioTrackID  string

	drawerOpen bool

	// Subtitles (original + Chinese translation)
	subtitles    []yt.SubtitleTrack
	activeSubIdx int
	subCues      []yt.SubtitleCue
	subBilingual bool
	subLoading   bool
	subGen       int

	// Interactions
	likeBusy  bool
	subBusy   bool
	laterBusy bool

	// Comments & related
	comments *ytCommentFeed
	playlist yt.Playlist
	played   map[string]bool // videos in this chain of related recommendations

	// Local hub timeline reporting (throttled on per-frame ticks)
	lastHubWall time.Time
}

func (yp *ytPlayer) isLive() bool {
	if yp == nil {
		return false
	}
	return yp.video.IsLive || yp.detail.IsLive || (yp.session != nil && yp.session.IsLive)
}

func (yp *ytPlayer) aiSubKey() string {
	if yp == nil || yp.video.ID == "" {
		return ""
	}
	return "yt:" + yp.video.ID
}

func (yp *ytPlayer) aiSubSource() aisub.StreamSource {
	if yp == nil || yp.video.ID == "" {
		return aisub.StreamSource{}
	}
	rawURL := ""
	if yp.session != nil {
		rawURL = yp.session.HLSManifestURL
	}
	return aisub.StreamSource{
		Key:      yp.aiSubKey(),
		URL:      rawURL,
		Live:     yp.isLive(),
		Duration: yp.duration(),
		Media:    yp.pl.live,
	}
}

func (yp *ytPlayer) duration() time.Duration {
	if yp == nil {
		return 0
	}
	if yp.pl.vp != nil {
		if sp, ok := yp.pl.vp.(*streamPlayer); ok && sp.engine != nil && sp.engine.Duration() > 0 {
			return sp.engine.Duration()
		}
		if cp, ok := yp.pl.vp.(hgClockPlayer); ok && cp.Duration() > 0 {
			return cp.Duration()
		}
	}
	if yp.detail.DurationSec > 0 {
		return time.Duration(yp.detail.DurationSec) * time.Second
	}
	if yp.video.DurationSec > 0 {
		return time.Duration(yp.video.DurationSec) * time.Second
	}
	return 0
}

func (yp *ytPlayer) resolveLivePos(pos time.Duration, liveSeeking bool) time.Duration {
	if yp.seeking {
		if !liveSeeking {
			yp.seeking = false
		} else {
			return yp.seekTo
		}
	}
	if pos > 0 {
		return pos
	}
	return yp.resume
}

func (yp *ytPlayer) at() time.Duration {
	if yp == nil {
		return 0
	}
	if yp.pl.vp != nil {
		if yp.pl.live != nil {
			if sp, ok := yp.pl.vp.(*streamPlayer); ok {
				sp.update()
			}
			return yp.resolveLivePos(yp.pl.live.Position(), yp.pl.live.Seeking())
		} else if cp, ok := yp.pl.vp.(hgClockPlayer); ok {
			return yp.resolveLivePos(cp.Position(), cp.Seeking())
		}
	}
	return yp.resume
}

func (yp *ytPlayer) releasePlayer() {
	if yp == nil {
		return
	}
	if yp.cancel != nil {
		yp.cancel()
		yp.cancel = nil
	}
	yp.pl.close()
	yp.pl = players{}
	yp.streamItag = 0
	yp.streamAV1 = false
	yp.loading = false
	yp.seeking = false
}

func (yp *ytPlayer) applyVolume(gain float64, muted bool) {
	if yp == nil {
		return
	}
	if yp.pl.live != nil {
		yp.pl.live.SetLoudnessNorm(loudnessNormNow.Load())
		yp.pl.live.SetMuted(muted)
		yp.pl.live.SetVolume(gain)
	}
	if cp, ok := yp.pl.vp.(hgClockPlayer); ok {
		cp.SetMuted(muted)
		cp.SetVolume(gain)
	}
}

func (yp *ytPlayer) applySpeed(speed float64) {
	if yp == nil || speed <= 0 {
		return
	}
	if yp.pl.live != nil {
		yp.pl.live.SetSpeed(speed)
	}
	if cp, ok := yp.pl.vp.(hgClockPlayer); ok {
		cp.SetSpeed(speed)
	}
}

func (yp *ytPlayer) playMedia(gain float64, muted bool) {
	if yp == nil || yp.pl.vp == nil {
		return
	}
	yp.pl.vp.Play()
	yp.applyVolume(gain, muted)
	if yp.pl.live != nil {
		yp.pl.live.Play()
	}
}

func (yp *ytPlayer) pauseMedia() {
	if yp == nil || yp.pl.vp == nil {
		return
	}
	yp.pl.vp.Pause()
	if yp.pl.live != nil {
		yp.pl.live.Pause()
	}
}

// jump is a seek the user asked for: the stage shows when it waits for data.
func (yp *ytPlayer) jump(t time.Duration) {
	yp.seekMedia(t)
	yp.seekWait.start()
}

func (yp *ytPlayer) seekMedia(t time.Duration) {
	if yp == nil {
		return
	}
	if yp.pl.live != nil {
		yp.pl.live.Seek(t)
	}
	if cp, ok := yp.pl.vp.(hgClockPlayer); ok {
		cp.Seek(t)
	}
	yp.seekTo = t
	yp.seeking = true
	yp.lastAt = t
	yp.resume = t
	yp.finished = false
}

func (a *app) ytPlaying() bool {
	if a.mode != modeYouTube || a.yt == nil {
		return false
	}
	top := a.yt.top()
	return top != nil && top.kind == ytPagePlayer
}

func (a *app) ytApplyVolume(gain float64, muted bool) {
	if a.yt != nil && a.yt.player != nil {
		a.yt.player.applyVolume(gain, muted)
	}
}

func (a *app) ytApplySpeed(speed float64) {
	if a.yt != nil && a.yt.player != nil {
		a.yt.player.applySpeed(speed)
	}
}

func (a *app) ytStopPlayer() {
	a.ytCheckpoint()
	if a.yt != nil && a.yt.player != nil {
		a.yt.player.releasePlayer()
		a.yt.player = nil
	}
	a.dropPicture(modeYouTube)
}

// ytCheckpoint puts the video playing, at where it is, on the cross-mode
// timeline. The stop paths, pause, seek, and completion call it.
func (a *app) ytCheckpoint() {
	y := a.yt
	if y == nil || y.player == nil {
		return
	}
	yp := y.player
	pos := yp.at()
	if yp.finished {
		if dur := yp.duration(); dur > 0 {
			pos = dur
		}
	}
	a.ytCheckpointAt(pos, true)
}

func (a *app) ytCheckpointAt(pos time.Duration, force bool) {
	y := a.yt
	if y == nil || y.player == nil {
		return
	}
	yp := y.player
	if yp.video.ID == "" || yp.pl.vp == nil {
		return
	}
	now := time.Now()
	if !force && !yp.lastHubWall.IsZero() && now.Sub(yp.lastHubWall) < ytCheckpointInterval {
		return
	}
	if yp.isLive() {
		yp.lastHubWall = now
		a.recordItem(hub.Item{
			Source: hub.YouTube, ID: yp.video.ID, Title: yp.video.Title,
			Author: yp.video.Author, Cover: yp.video.Cover,
			Live: true,
		})
		return
	}
	if pos <= 0 {
		return
	}
	yp.lastHubWall = now
	a.recordItem(hub.Item{
		Source: hub.YouTube, ID: yp.video.ID, Title: yp.video.Title,
		Author: yp.video.Author, Cover: yp.video.Cover,
		Duration: yp.duration(), Progress: pos,
	})
}

func (yp *ytPlayer) ended(at, dur time.Duration) bool {
	if yp.isLive() || yp.seeking || yp.dragging {
		return false
	}
	if errors.Is(yp.pl.vp.Err(), io.EOF) {
		return true
	}
	if yp.pl.live != nil {
		if reporter, ok := any(yp.pl.live).(hgEndReporter); ok && reporter.Ended() {
			return true
		}
	}
	if sp, ok := yp.pl.vp.(*streamPlayer); ok && sp.engine != nil && sp.engine.Ended() {
		return true
	}
	return dur > 0 && at >= dur-500*time.Millisecond
}

func (yp *ytPlayer) trackIndex() int {
	return slices.IndexFunc(yp.playlist.Items, func(v yt.Video) bool { return v.ID == yp.video.ID })
}

func (yp *ytPlayer) mergePlaylist(list yt.Playlist) {
	if len(list.Items) == 0 {
		return
	}
	yp.playlist.Title = ytFirstNonEmpty(list.Title, yp.playlist.Title)
	seen := make(map[string]bool, len(yp.playlist.Items))
	for _, v := range yp.playlist.Items {
		seen[v.ID] = true
	}
	// A radio refresh can start at the current track. Keep previous tracks
	// available for back navigation and append only new suggestions.
	for _, v := range list.Items {
		if !seen[v.ID] {
			seen[v.ID] = true
			v.PlaylistID = yp.video.PlaylistID
			yp.playlist.Items = append(yp.playlist.Items, v)
		}
	}
}

func (a *app) ytAutoAdvance(yp *ytPlayer) bool {
	if !a.autoNext || a.yt == nil || a.yt.player != yp {
		return false
	}
	items := yp.detail.Related
	if yp.video.PlaylistID != "" {
		i := yp.trackIndex()
		if i < 0 {
			return false
		}
		items = yp.playlist.Items[i+1:]
	}
	for _, v := range items {
		if v.ID != "" && !v.IsLive && v.PlaylistID == yp.video.PlaylistID && !yp.played[v.ID] {
			a.ytStartVideo(v, 0, yp)
			return true
		}
	}
	return false
}

func (a *app) ytUpdatePlayback(yp *ytPlayer, at, dur time.Duration) {
	if yp == nil || yp.pl.vp == nil || yp.paused {
		return
	}
	yp.lastAt = at
	yp.resume = at
	if yp.ended(at, dur) {
		yp.finished = true
		yp.paused = true
		if dur > 0 {
			yp.lastAt, yp.resume = dur, dur
		}
		yp.pauseMedia()
		if !a.ytAutoAdvance(yp) {
			a.ytCheckpointAt(yp.resume, true)
		}
		return
	}
	a.ytCheckpointAt(at, false)
}

func (a *app) ytTogglePlay() {
	if a.yt == nil || a.yt.player == nil || a.yt.player.pl.vp == nil {
		return
	}
	yp := a.yt.player
	if yp.paused {
		if yp.finished {
			yp.jump(0)
		}
		yp.paused = false
		yp.playMedia(a.sound(modeYouTube))
	} else {
		yp.paused = true
		yp.pauseMedia()
		a.ytCheckpoint()
	}
}

func (a *app) ytSeekRelative(delta time.Duration) {
	if a.yt == nil || a.yt.player == nil || a.yt.player.pl.vp == nil {
		return
	}
	yp := a.yt.player
	dur := yp.duration()
	target := max(0, yp.at()+delta)
	if dur > 0 && target > dur {
		target = dur
	}
	yp.jump(target)
	a.ytCheckpoint()
}

func (a *app) ytOpenVideo(v yt.Video) {
	a.ytOpenVideoAt(v, 0)
}

// ytOpenVideoAt opens v at resume, as the hub's history does.
func (a *app) ytOpenVideoAt(v yt.Video, resume time.Duration) {
	a.ytStartVideo(v, resume, nil)
}

func (a *app) ytStartVideo(v yt.Video, resume time.Duration, from *ytPlayer) {
	if strings.TrimSpace(v.ID) == "" {
		return
	}
	y := a.ensureYT()
	if y == nil {
		return
	}
	a.ytStopPlayer()

	if from == nil && a.ytTheater && a.mode == modeYouTube && !a.theater && !a.fullScreen() { // 网页全屏属于主窗口
		a.theater = true
	}
	yp := &ytPlayer{
		video:        v,
		detail:       yt.VideoDetail{Video: v},
		wantHeight:   a.ytQuality,
		activeSubIdx: -1,
		subBilingual: true,
		comments:     newYTCommentFeed(),
	}
	if from != nil {
		yp.drawerOpen = from.drawerOpen
		yp.played = from.played
		if v.PlaylistID != "" {
			yp.playlist = from.playlist
		}
	} else if v.PlaylistID != "" {
		yp.playlist.Title = v.Title
	}
	if v.PlaylistID == "" {
		if yp.played == nil {
			yp.played = make(map[string]bool)
		}
		yp.played[v.ID] = true
	}
	p := &ytPage{
		kind:  ytPagePlayer,
		title: ytFirstNonEmpty(v.Title, v.ID),
		video: v,
	}
	if top := y.top(); top != nil && top.kind == ytPagePlayer {
		y.stack[len(y.stack)-1] = p
	} else {
		y.stack = append(y.stack, p)
	}
	y.player = yp
	a.ytLoadWatchAndPlay(yp, resume)
}

func (a *app) ytLoadWatchAndPlay(yp *ytPlayer, resume time.Duration) {
	a.ytLoadPlayback(yp, resume, 0)
}

func (a *app) ytRetrySDR(yp *ytPlayer, rejectedItag int, resume time.Duration, err error) bool {
	if rejectedItag == 0 || yp.session == nil || !errors.Is(err, media.ErrNoCompatibleDisplayVideo) {
		return false
	}
	a.ytLoadPlayback(yp, resume, rejectedItag)
	return true
}

// ytRetryWithoutAV1 plays yp again in H.264 when its AV1 stream failed
// before a picture: the system said it decodes AV1 and did not, and 1080p
// beats a black screen (#1072). AV1 stays off until the next launch.
func (a *app) ytRetryWithoutAV1(yp *ytPlayer, failed bool, resume time.Duration) bool {
	y := a.yt
	if !failed || y == nil || !y.cfg.AllowAV1 {
		return false
	}
	log.Printf("youtube: AV1 failed before its first picture, H.264 from now on")
	y.cfg.AllowAV1 = false
	a.ytLoadPlayback(yp, resume, 0)
	yp.status = "AV1 解码失败，正在改用 H.264…"
	return true
}

func (a *app) ytLoadPlayback(yp *ytPlayer, resume time.Duration, rejectedItag int) {
	y := a.yt
	if y == nil || y.svc == nil || yp == nil || yp.video.ID == "" {
		return
	}
	keepPaused := yp.paused && (yp.pl.vp != nil || yp.loading || rejectedItag != 0)
	pauseOnOpen := a.pauseOnOpen()
	yp.releasePlayer()
	ctx, cancel := context.WithCancel(context.Background())
	yp.cancel = cancel
	yp.loading = true
	yp.adWait, yp.adWaitFrom = 0, time.Time{}
	yp.status = "正在获取视频信息…"
	var retrySession *yt.WatchSession
	if rejectedItag != 0 {
		retrySession = yp.session
		yp.status = "当前显示输出不支持此视频轨，正在切换到 SDR…"
	}
	yp.loadGen++
	yp.errMsg, yp.errHint = "", ""
	yp.signIn = false
	yp.resume = max(0, resume)

	gen := yp.loadGen
	videoID, playlistID := yp.video.ID, yp.video.PlaylistID
	wantH := yp.wantHeight
	wantAudio := yp.wantAudioTrackID
	svc := y.svc
	allowAV1 := y.cfg.AllowAV1
	preferH264 := y.cfg.PreferH264 || !allowAV1
	native := a.win != nil && media.NativeAvailable
	openFn := a.openYTStream
	if openFn == nil {
		if native && resume == 0 {
			openFn = a.openYTStreamNativeImmediate
		} else {
			openFn = a.openHGStreamDefault
		}
	}
	prepFn := a.prepareYTSABR
	if prepFn == nil {
		a.ytWeb.a = a
		a.ytWeb.open() // robots.txt loads while the watch page downloads
		prepFn = func(c context.Context, s yt.Service, ws *yt.WatchSession) (string, []byte, error) {
			return a.ytWeb.PrepareSABR(c, s, ws)
		}
	}

	go func() {
		start := time.Now()
		var watched, signed time.Duration
		ws := retrySession
		var err error
		if ws == nil {
			if cached, ok := y.prefetch.take(ctx, videoID); ok {
				ws = cached
			} else {
				wctx, wcancel := context.WithTimeout(ctx, ytRequestTimeout)
				ws, err = svc.Watch(wctx, videoID)
				wcancel()
			}
		}
		watched = time.Since(start)
		if err != nil {
			a.post(func() {
				if a.yt != y || y.player != yp || yp.loadGen != gen {
					return
				}
				yp.loading = false
				yp.errMsg = "载入失败：" + err.Error()
			})
			return
		}

		// Publish detail, chapters, related videos, and subtitle list immediately while stream prepares.
		a.post(func() {
			if retrySession != nil || a.yt != y || y.player != yp || yp.loadGen != gen {
				return
			}
			yp.session = ws
			yp.detail = ws.Detail
			if ws.Detail.Title != "" {
				yp.video.Title = ws.Detail.Title
				if top := y.top(); top != nil && top.kind == ytPagePlayer {
					top.title = ws.Detail.Title
				}
			}
			if ws.Detail.Author != "" {
				yp.video.Author = ws.Detail.Author
				yp.video.ChannelID = ws.Detail.ChannelID
				yp.video.AuthorAvatar = ws.Detail.AuthorAvatar
			}
			if ws.Detail.DurationSec > 0 {
				yp.video.DurationSec = ws.Detail.DurationSec
				yp.video.DurationText = ws.Detail.DurationText
			}
			yp.heights = yt.AvailableHeights(ws.Formats, allowAV1)
			yp.av1Heights = nil
			if !allowAV1 {
				yp.av1Heights = yt.AV1OnlyHeights(ws.Formats)
			}
			yp.audioTracks = yt.AvailableAudioTracks(ws.Formats)
			yp.subtitles = ws.Subtitles
			yp.status = "正在准备原生播放流…"
			if ws.Detail.CommentsToken != "" {
				yp.comments.token = ws.Detail.CommentsToken
				a.ytLoadComments(yp, true)
			}
			if !a.subtitlesOff && len(ws.Subtitles) > 0 && yp.activeSubIdx < 0 {
				idx := pickYTSubtitleTrack(ws.Subtitles)
				if idx >= 0 {
					a.ytSelectSubtitle(yp, idx)
				}
			}
		})

		if (retrySession == nil && (ws.DetailPending || ws.AccountPending)) || playlistID != "" {
			needPage := ws.DetailPending || playlistID != ""
			needAccount := ws.AccountPending
			chID := ws.Detail.ChannelID
			go func() {
				dctx, dcancel := context.WithTimeout(ctx, ytRequestTimeout)
				var det yt.VideoDetail
				var derr error
				if lists, ok := svc.(yt.PlaylistDetailer); ok && playlistID != "" {
					det, derr = lists.WatchDetailInPlaylist(dctx, videoID, chID, playlistID)
				} else {
					det, derr = svc.WatchDetail(dctx, videoID, chID, needPage)
				}
				dcancel()
				if derr != nil {
					return
				}
				a.post(func() {
					if a.yt != y || y.player != yp || yp.loadGen != gen {
						return
					}
					mergeYTWatchDetail(yp, det, needAccount)
					if playlistID != "" {
						yp.mergePlaylist(det.Playlist)
					}
					if yp.finished && a.ytAutoAdvance(yp) {
						return
					}
					if yp.detail.CommentsToken != "" && yp.comments.token == "" {
						yp.comments.token = yp.detail.CommentsToken
						a.ytLoadComments(yp, true)
					}
				})
			}()
		}

		if ws.PlayabilityErr != "" {
			a.post(func() {
				if a.yt != y || y.player != yp || yp.loadGen != gen {
					return
				}
				yp.loading = false
				yp.errMsg = "YouTube 提示：" + ws.PlayabilityErr
				yp.signIn = ws.NeedSignIn
				if y.signedIn && ws.NeedSignIn {
					yp.errHint = ytProxyHint
				}
			})
			return
		}

		var (
			pl         players
			stream     extStream
			selH       int
			selFPS     int
			selItag    int
			selAV1     bool
			av1Failed  bool
			selAudioID string
		)
		if ws.IsLive && ws.HLSManifestURL != "" {
			opts := media.StreamOptions{
				Headers:  svc.MediaHeaders(),
				Client:   svc.MediaClient(),
				Loudness: ws.Loudness,
			}
			stream = extStream{url: ws.HLSManifestURL, opts: opts, live: true}
			pl, err = openFn(ctx, ws.HLSManifestURL, opts, native)
		} else {
			if ws.ServerABRURL == "" || len(ws.UstreamerConfig) == 0 {
				err = fmt.Errorf("未获取到 SABR 播放流（可能是受 DRM 保护或受限视频，可点击「浏览器打开」）")
			} else {
				formats := ws.Formats
				if rejectedItag != 0 {
					formats = slices.DeleteFunc(slices.Clone(formats), func(f yt.Format) bool {
						return f.IsVideo && (f.IsHDR || f.Itag == rejectedItag)
					})
				}
				vFmt, aFmt := yt.PickFormatsWithAudio(formats, wantH, wantAudio, preferH264, ytPickAV1(allowAV1, wantH))
				if vFmt == nil {
					if rejectedItag != 0 {
						err = errors.New("当前显示输出没有兼容的 SDR 视频轨")
					} else {
						err = errors.New("未找到可硬件解码的视频轨")
					}
				} else {
					selH, selFPS = vFmt.Res(), vFmt.FPS
					selAV1 = strings.HasPrefix(strings.ToLower(vFmt.Codecs), "av01")
					if rejectedItag == 0 {
						selItag = vFmt.Itag
					}
					if aFmt != nil {
						selAudioID = aFmt.AudioTrackID
					}
					if a.prepareYTSABR == nil && !a.ytWeb.isWarm(ws.PlayerJSURL) {
						go ytPreconnectMedia(ctx, svc, ws.ServerABRURL)
					}
					var solvedURL string
					var poToken []byte
					solvedURL, poToken, err = prepFn(ctx, svc, ws)
					signed = time.Since(start) - watched
					if err == nil {
						sabrSrc := a.ytSABRSource(svc, ws, vFmt, aFmt, solvedURL, poToken, prepFn, func(wait time.Duration) {
							a.post(func() {
								if a.yt != y || y.player != yp || yp.loadGen != gen {
									return
								}
								yp.adWait, yp.adWaitFrom = wait, time.Time{}
							})
						})
						opts := media.StreamOptions{
							Headers:  svc.MediaHeaders(),
							Client:   svc.MediaClient(),
							SABR:     sabrSrc,
							Loudness: ws.Loudness,
						}
						stream = extStream{opts: opts, live: ws.IsLive}
						pl, err = openFn(ctx, "", opts, native)
						av1Failed = err != nil && selAV1
						if errors.Is(err, media.ErrSABRLiveUnsupported) {
							err = errors.New("Windows 版暂不支持播放 YouTube 直播，可点击「浏览器打开」观看")
						}
					}
				}
			}
		}

		log.Printf("youtube: %s opened in %v: watch %v, sign %v, stream %v, err %v", videoID,
			time.Since(start).Round(time.Millisecond), watched.Round(time.Millisecond), signed.Round(time.Millisecond),
			(time.Since(start) - watched - signed).Round(time.Millisecond), err)
		a.post(func() {
			if a.yt != y || y.player != yp || yp.loadGen != gen || ctx.Err() != nil {
				pl.close()
				cancel()
				return
			}
			yp.loading = false
			yp.adWait, yp.adWaitFrom = 0, time.Time{}
			// /next can outlive stream startup. releasePlayer cancels it on a track change.
			if err != nil {
				yp.cancel = nil
				cancel()
				pl.close()
				if !a.ytRetrySDR(yp, selItag, resume, err) && !a.ytRetryWithoutAV1(yp, av1Failed, resume) {
					yp.errMsg = err.Error()
				}
				return
			}
			yp.pl, yp.stream = pl, stream
			yp.streamItag = selItag
			yp.streamAV1 = selAV1
			yp.curHeight = selH
			yp.curFPS = selFPS
			yp.curAudioTrackID = selAudioID
			yp.errMsg, yp.errHint = "", ""
			yp.finished = false
			speed := a.speedOf(modeYouTube)
			if speed <= 0 {
				speed = 1
			}
			yp.applySpeed(speed)
			if resume > 0 {
				yp.seekMedia(resume)
			}
			volumeNow.Store(a.loudness())
			yp.paused = keepPaused || pauseOnOpen()
			if yp.paused {
				yp.applyVolume(a.sound(modeYouTube))
				yp.pauseMedia()
			} else {
				yp.playMedia(a.sound(modeYouTube))
			}
		})
	}()
}

// ytSABRSource is the SABR stream of ws in the formats picked, solved and
// with its PO token as prep gives them: what plays it and what saves it
// (ytDownload) sign, mint and reload alike. onBackoff hears YouTube hold it
// back for the ad it would have shown.
func (a *app) ytSABRSource(svc yt.Service, ws *yt.WatchSession, vFmt, aFmt *yt.Format, solvedURL string, poToken []byte,
	prep func(context.Context, yt.Service, *yt.WatchSession) (string, []byte, error), onBackoff func(time.Duration)) *media.SABRSource {
	var jsMu sync.Mutex
	curJSURL := ws.PlayerJSURL
	src := &media.SABRSource{
		VideoID:         ws.VideoID,
		StreamingURL:    solvedURL,
		UstreamerConfig: ws.UstreamerConfig,
		PoToken:         poToken,
		ClientNameID:    1,
		ClientVersion:   ws.ClientVersion,
		Video:           ytFormatToSABR(*vFmt),
		Duration:        time.Duration(ws.Detail.DurationSec) * time.Second,
		Live:            ws.IsLive,
		OnMintPo: func(mctx context.Context) ([]byte, error) {
			a.ytWeb.a = a
			return a.ytWeb.MintPoToken(mctx, svc, ws.VideoID)
		},
		OnBackoff: onBackoff,
		OnSolveN: func(sctx context.Context, origN string) (string, error) {
			jsMu.Lock()
			jsURL := curJSURL
			jsMu.Unlock()
			if jsURL == "" {
				return origN, nil
			}
			a.ytWeb.a = a
			return a.ytWeb.SolveN(sctx, svc, jsURL, origN)
		},
		OnReload: func(rctx context.Context, _ string) (media.SABRReloadResult, error) {
			nws, rerr := svc.Watch(rctx, ws.VideoID)
			if rerr != nil {
				return media.SABRReloadResult{}, rerr
			}
			nu, np, perr := prep(rctx, svc, nws)
			if perr != nil {
				return media.SABRReloadResult{}, perr
			}
			if nws.PlayerJSURL != "" {
				jsMu.Lock()
				curJSURL = nws.PlayerJSURL
				jsMu.Unlock()
			}
			return media.SABRReloadResult{
				StreamingURL:    nu,
				UstreamerConfig: nws.UstreamerConfig,
				PoToken:         np,
			}, nil
		},
	}
	if aFmt != nil {
		at := ytFormatToSABR(*aFmt)
		src.Audio = &at
	}
	return src
}

func (a *app) openYTStreamNativeImmediate(ctx context.Context, rawURL string, opts media.StreamOptions, _ bool) (players, error) {
	opts.LoudnessNorm = loudnessNormNow.Load()
	live, err := media.OpenNativeWithOptions(ctx, rawURL, opts, true)
	if err != nil {
		return players{}, err
	}
	if ctx.Err() != nil {
		live.Close()
		return players{}, ctx.Err()
	}
	var w, h int
	if opts.SABR != nil {
		w, h = opts.SABR.Video.Width, opts.SABR.Video.Height
	}
	return players{
		live: live,
		vp:   &streamPlayer{live: live, native: true, width: w, height: h},
	}, nil
}

func mergeYTWatchDetail(yp *ytPlayer, det yt.VideoDetail, applyAccount bool) {
	if det.Title != "" && yp.detail.Title == "" {
		yp.detail.Title = det.Title
		yp.video.Title = det.Title
	}
	if det.Author != "" {
		yp.detail.Author = det.Author
		yp.video.Author = det.Author
	}
	if det.ChannelID != "" {
		yp.detail.ChannelID = det.ChannelID
		yp.video.ChannelID = det.ChannelID
	}
	if det.AuthorAvatar != "" {
		yp.detail.AuthorAvatar = det.AuthorAvatar
		yp.video.AuthorAvatar = det.AuthorAvatar
	}
	if det.SubCountText != "" {
		yp.detail.SubCountText = det.SubCountText
	}
	if det.ViewText != "" {
		yp.detail.ViewText = det.ViewText
		yp.video.ViewText = det.ViewText
	}
	if det.PublishText != "" {
		yp.detail.PublishText = det.PublishText
		yp.video.PublishText = det.PublishText
	}
	if det.LikesText != "" {
		yp.detail.LikesText = det.LikesText
	}
	if det.FullDescription != "" {
		yp.detail.FullDescription = det.FullDescription
	}
	if len(det.Chapters) > 0 {
		yp.detail.Chapters = det.Chapters
	}
	if len(det.Related) > 0 {
		yp.detail.Related = det.Related
	}
	if det.CommentsToken != "" {
		yp.detail.CommentsToken = det.CommentsToken
	}
	if applyAccount {
		yp.detail.Liked = det.Liked
		yp.detail.Subscribed = det.Subscribed
	}
}

func ytFormatToSABR(f yt.Format) media.SABRTrack {
	return media.SABRTrack{
		Itag:          f.Itag,
		LastModified:  f.LastModified,
		Xtags:         f.Xtags,
		MimeType:      f.MimeType,
		Codecs:        f.Codecs,
		Width:         f.Width,
		Height:        f.Height,
		FPS:           f.FPS,
		Bitrate:       f.Bitrate,
		AudioChannels: f.AudioChannels,
		AudioTrackID:  f.AudioTrackID,
		IsHDR:         f.IsHDR,
		IsDRC:         f.IsDRC,
	}
}

func pickYTSubtitleTrack(tracks []yt.SubtitleTrack) int {
	if len(tracks) == 0 {
		return -1
	}
	// 1. Prefer official Chinese human captions.
	for i, tr := range tracks {
		if !tr.Auto && isChineseSubtitleLang(tr.Lang) {
			return i
		}
	}
	// 2. Prefer English human captions (cleanest to auto-translate).
	for i, tr := range tracks {
		if !tr.Auto && strings.HasPrefix(strings.ToLower(tr.Lang), "en") {
			return i
		}
	}
	// 3. Any human caption track.
	for i, tr := range tracks {
		if !tr.Auto {
			return i
		}
	}
	// 4. First auto-generated track.
	return 0
}

func (a *app) ytSelectSubtitle(yp *ytPlayer, idx int) {
	y := a.yt
	if y == nil || y.svc == nil || yp == nil {
		return
	}
	if idx < 0 || idx >= len(yp.subtitles) {
		yp.activeSubIdx = -1
		yp.subCues = nil
		yp.subLoading = false
		yp.subGen++
		return
	}
	yp.activeSubIdx = idx
	yp.subCues = nil
	yp.subLoading = true
	yp.subGen++
	gen := yp.subGen
	tr := yp.subtitles[idx]
	svc := y.svc
	wantTrans := !a.subTranslateOff && !isChineseSubtitleLang(tr.Lang)
	targetLang := a.subtitleTranslateTarget()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cues, err := svc.FetchSubtitles(ctx, tr)
		cancel()
		a.post(func() {
			if a.yt != y || y.player != yp || yp.subGen != gen {
				return
			}
			yp.subLoading = false
			if err != nil {
				return
			}
			yp.subCues = cues
		})
		if err != nil || !wantTrans || len(cues) == 0 {
			return
		}
		tctx, tcancel := context.WithTimeout(context.Background(), 45*time.Second)
		translated, terr := svc.TranslateSubtitles(tctx, cues, targetLang)
		tcancel()
		if terr != nil {
			return
		}
		a.post(func() {
			if a.yt != y || y.player != yp || yp.subGen != gen {
				return
			}
			yp.subCues = translated
		})
	}()
}

func (a *app) ytLoadComments(yp *ytPlayer, reset bool) {
	y := a.yt
	if y == nil || y.svc == nil || yp == nil || yp.comments == nil {
		return
	}
	cf := yp.comments
	tok := cf.cont
	if reset {
		tok = cf.token
		cf.gen++
		cf.items = nil
		cf.seen = map[string]bool{}
		cf.cont = ""
		cf.hasMore = true
		cf.err = ""
	}
	if tok == "" || cf.loading {
		return
	}
	cf.loading = true
	gen := cf.gen
	svc := y.svc

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), ytRequestTimeout)
		page, err := svc.Comments(ctx, tok)
		cancel()
		a.post(func() {
			if a.yt != y || y.player != yp || cf.gen != gen {
				return
			}
			cf.loading = false
			cf.loaded = true
			if err != nil {
				cf.err = err.Error()
				return
			}
			if page.TotalText != "" {
				cf.total = page.TotalText
			}
			added := cf.appendUnique(page.Items)
			cf.cont = page.Continuation
			cf.hasMore = page.HasMore && page.Continuation != "" && added > 0
		})
	}()
}

func (a *app) ytToggleReplies(yp *ytPlayer, cm yt.Comment) {
	if yp == nil || yp.comments == nil || cm.ReplyToken == "" {
		return
	}
	th := yp.comments.threads[cm.ID]
	if th == nil {
		th = &ytReplyThread{seen: map[string]bool{}, cont: cm.ReplyToken, hasMore: true}
		yp.comments.threads[cm.ID] = th
	}
	th.open = !th.open
	if th.open && !th.loaded {
		a.ytLoadReplies(yp, th)
	}
}

// ytLoadReplies loads th's next page of replies.
func (a *app) ytLoadReplies(yp *ytPlayer, th *ytReplyThread) {
	y := a.yt
	if y == nil || y.svc == nil || th.loading || th.cont == "" {
		return
	}
	th.loading = true
	th.err = ""
	th.gen++
	gen := th.gen
	tok := th.cont
	svc := y.svc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), ytRequestTimeout)
		page, err := svc.Comments(ctx, tok)
		cancel()
		a.post(func() {
			if a.yt != y || y.player != yp || th.gen != gen {
				return
			}
			th.loading = false
			th.loaded = true
			if err != nil {
				th.err = err.Error()
				return
			}
			for _, it := range page.Items {
				if !th.seen[it.ID] {
					th.seen[it.ID] = true
					th.items = append(th.items, it)
				}
			}
			th.cont = page.Continuation
			th.hasMore = page.HasMore && page.Continuation != ""
		})
	}()
}

func (a *app) ytToggleLike(yp *ytPlayer) {
	y := a.yt
	if y == nil || y.svc == nil || yp == nil || yp.likeBusy {
		return
	}
	if !y.signedIn {
		a.ytOpenLogin()
		return
	}
	want := !yp.detail.Liked
	yp.likeBusy = true
	vid := yp.video.ID
	svc := y.svc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		err := svc.SetLiked(ctx, vid, want)
		cancel()
		a.post(func() {
			yp.likeBusy = false
			if err != nil {
				a.toast = "操作失败：" + err.Error()
				return
			}
			yp.detail.Liked = want
			a.toast = onOff(want, "已点赞", "已取消点赞")
		})
	}()
}

func (a *app) ytToggleSubscribe(yp *ytPlayer) {
	y := a.yt
	if y == nil || y.svc == nil || yp == nil || yp.subBusy || yp.detail.ChannelID == "" {
		return
	}
	if !y.signedIn {
		a.ytOpenLogin()
		return
	}
	want := !yp.detail.Subscribed
	yp.subBusy = true
	cid := yp.detail.ChannelID
	svc := y.svc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		err := svc.SetSubscribed(ctx, cid, want)
		cancel()
		a.post(func() {
			yp.subBusy = false
			if err != nil {
				a.toast = "订阅操作失败：" + err.Error()
				return
			}
			yp.detail.Subscribed = want
			a.toast = onOff(want, "已订阅频道", "已取消订阅")
		})
	}()
}

func (a *app) ytAddToWatchLater(yp *ytPlayer) {
	y := a.yt
	if y == nil || y.svc == nil || yp == nil || yp.laterBusy {
		return
	}
	if !y.signedIn {
		a.ytOpenLogin()
		return
	}
	yp.laterBusy = true
	vid := yp.video.ID
	svc := y.svc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		err := svc.AddToWatchLater(ctx, vid)
		cancel()
		a.post(func() {
			yp.laterBusy = false
			if err != nil {
				a.toast = "加入稍后观看失败：" + err.Error()
				return
			}
			a.toast = "已加入稍后观看"
		})
	}()
}

func ytActiveCue(cues []yt.SubtitleCue, at time.Duration) (yt.SubtitleCue, bool) {
	if len(cues) == 0 {
		return yt.SubtitleCue{}, false
	}
	lo, hi := 0, len(cues)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		c := cues[mid]
		if at < c.Start {
			hi = mid - 1
		} else if at > c.End {
			lo = mid + 1
		} else {
			return c, true
		}
	}
	return yt.SubtitleCue{}, false
}

// --- 16:9 YouTube Watch Page UI ---

// watchFootMaxHeight is how tall what reads under a player's stage, its
// description and buttons, grows in a window winH tall, B 站's and
// YouTube's: a long description, opened, scrolls there rather than crushing
// the stage.

// watchDesc is the description under a watch page's stage: two lines until
// 展开 opens the rest, its text selectable to copy (#215). text draws it at
// lines, 0 for all, and returns its paragraph; more, if not nil, draws what
// only the opened description shows. 展开 shows only while there is more.

// descRuns is a B 站 or YouTube description at lines: its links open where
// they point, as a comment's.
func (a *app) descRuns(c *ui.Context, desc string, lines int) ui.Element {
	if biliLinkPattern.MatchString(desc) {
		return a.biliCommentRuns(c, nil, bili.Comment{Content: desc}, 13, lines)
	}
	return ui.Text(c, tl(desc)).FontSize(13).TextColor(pal.muted).MaxLines(lines).Selectable()
}

func (a *app) ytActionPill(c *ui.Context, key, label string, active bool) bool {
	btn := ui.ButtonBase(c.Key(key)).Height(32).PaddingX(12).Radius(16).Center().FocusRing(false).Label(tl(label))
	if active {
		btn.Background(pal.accent.Alpha(0.16)).Border(1, pal.accent.Alpha(0.45))
	} else {
		btn.Background(onOff(btn.Hovered(), pal.pillHoverBg, pal.pillBg)).Border(1, pal.pillBorder)
	}
	btn.Children(func() {
		ui.Text(c, tl(label)).FontSize(12.5).FontWeight(500).TextColor(onOff(active, pal.accent, pal.text)).SingleLine()
	})
	return btn.Clicked()
}

// ytDrawer is the side panel as B 站's (biliDrawer): the channel, then the
// chapters, comments and related videos under tabs, apart by hairlines.

// ytDrawerChapters are the chapters as B 站's 选集 without covers: the title,
// and where it starts under it; the one playing tinted.

func (a *app) ytDrawerComments(c *ui.Context, y *ytApp, yp *ytPlayer) {
	cf := yp.comments
	if cf == nil {
		return
	}
	n := len(cf.items)
	cf.list.KeepOffset = true
	ui.List(c.Key("yt-cm-list"), &cf.list, n+1, func(i int) {
		if i >= n-2 && cf.hasMore && !cf.loading && cf.err == "" && cf.cont != "" {
			a.ytLoadComments(yp, false)
		}
		if i == n {
			ui.Column(c.Key("yt-cm-foot")).Padding(12, 14, 20, 14).AlignItems(ui.Center).Gap(6).Children(func() {
				switch {
				case cf.err != "":
					ui.Text(c, tl(cf.err)).FontSize(12).TextColor(pal.faint).TextAlign(ui.Center)
				case cf.loading:
					ui.Text(c, tl("正在加载评论…")).FontSize(12).TextColor(pal.faint)
				case n == 0:
					ui.Text(c, tl("暂无评论")).FontSize(12).TextColor(pal.faint)
				case !cf.hasMore:
					ui.Text(c, tl("没有更多评论了")).FontSize(11.5).TextColor(pal.faint)
				}
			})
			return
		}
		a.ytCommentItem(c, y, yp, cf.items[i])
	}).Grow(1)
}

// ytCommentItem is a comment as B 站's (biliCommentItem), in the scale every
// comment list draws in: who wrote it, what, when and its likes, then its
// replies.
func (a *app) ytCommentItem(c *ui.Context, y *ytApp, yp *ytPlayer, cm yt.Comment) {
	ui.Column(c.Key("ytcm:"+cm.ID)).Padding(14, cmPadX, 0, cmPadX).Children(func() {
		ui.Row(c).Gap(cmGap).AlignItems(ui.Start).Children(func() {
			a.ytAvatar(c, y, cm.Avatar, cm.Author, cmAvatar)
			ui.Column(c).Gap(6).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ytCommenterLine(c, yp, cm, cmText-2)
				a.ytCommentText(c, cm.Text, cmText)
				ytCommentMeta(c, cm)
				a.ytCommentReplies(c, y, yp, cm)
			})
		})
		ui.Box(c).Height(1).Background(pal.hairline).Margin(14, 0, 0, cmAvatar+cmGap)
	})
}

// ytCommenterLine is who wrote cm, marked when it is the channel's own or
// pinned.
func ytCommenterLine(c *ui.Context, yp *ytPlayer, cm yt.Comment, size float32) {
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl(ytFirstNonEmpty(cm.Author, "YouTube 用户"))).FontSize(size).FontWeight(600).TextColor(pal.muted).SingleLine().Shrink(1).MinWidth(0)
		if cm.ChannelID != "" && cm.ChannelID == yp.detail.ChannelID {
			biliTag(c, "作者", white, pal.accent)
		}
		if cm.Pinned {
			biliTag(c, "置顶", pal.accent, pal.accent.Alpha(0.14))
		}
	})
}

func (a *app) ytCommentText(c *ui.Context, text string, size float32) {
	if biliLinkPattern.MatchString(text) {
		a.biliCommentRuns(c, nil, bili.Comment{Content: text}, size, 0)
		return
	}
	ui.Text(c, tl(text)).FontSize(size).LineHeight(cmLineHeight).TextColor(pal.text).Selectable()
}

// ytCommentMeta is when cm was written and its likes, as B 站's meta line.
func ytCommentMeta(c *ui.Context, cm yt.Comment) {
	ui.Row(c).Height(26).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl(cm.TimeText)).FontSize(cmSmall).TextColor(pal.faint).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if cm.Likes != "" && cm.Likes != "0" {
			ui.Row(c).Gap(4).PaddingX(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconThumb).Size(14, 14).TextColor(pal.faint)
				ui.Text(c, tl(cm.Likes)).FontSize(cmSmall).TextColor(pal.faint)
			})
		}
	})
}

// ytCommentReplies are the replies to cm once opened, in a tinted box as
// B 站's thread, a page at a time.
func (a *app) ytCommentReplies(c *ui.Context, y *ytApp, yp *ytPlayer, cm yt.Comment) {
	if cm.ReplyToken == "" {
		return
	}
	th := yp.comments.threads[cm.ID]
	if th == nil || !th.open {
		if biliTextButton(c, "ytrep:"+cm.ID, fmt.Sprintf("共 %d 条回复 ›", max(1, cm.ReplyCount))) {
			a.ytToggleReplies(yp, cm)
		}
		return
	}
	ui.Column(c.Key("ytth:"+cm.ID)).Margin(4, 0, 0, 0).Padding(12, 12, 8, 12).Gap(14).Radius(8).
		Background(pal.hover).Children(func() {
		for _, rep := range th.items {
			ui.Row(c.Key("ytri:" + rep.ID)).Gap(10).AlignItems(ui.Start).Children(func() {
				a.ytAvatar(c, y, rep.Avatar, rep.Author, cmReplyAvatar)
				ui.Column(c).Gap(4).Grow(1).Shrink(1).MinWidth(0).Children(func() {
					ytCommenterLine(c, yp, rep, cmReplyText-2)
					a.ytCommentText(c, rep.Text, cmReplyText)
					ytCommentMeta(c, rep)
				})
			})
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			switch {
			case th.loading:
				ui.Text(c, tl("正在加载回复…")).FontSize(cmLink).TextColor(pal.faint)
			case th.err != "":
				ui.Text(c, tl(th.err)).FontSize(cmLink).TextColor(pal.accent).Shrink(1)
			case th.hasMore && th.cont != "":
				if biliTextButton(c, "ytmore:"+cm.ID, "加载更多回复") {
					a.ytLoadReplies(yp, th)
				}
			}
			if biliTextButton(c, "ytrep:"+cm.ID, "收起回复") {
				a.ytToggleReplies(yp, cm)
			}
		})
	})
}

// ytSupportsAV1Hardware lets SABR pick AV1, and above 1080p, where the system
// decodes AV1 in hardware: M3 and later Macs, and Windows with the AV1 Video
// Extension and a GPU that decodes it, through the muxed fMP4 bridge.
func ytSupportsAV1Hardware() bool { return media.SABRSupportsAV1() }

// av1StoreURL opens Microsoft's free "AV1 Video Extension" in the Store.
const av1StoreURL = "ms-windows-store://pdp/?ProductId=9MVZQVXJBQ9V&mode=mini"

// ytAV1Requirement is what this system needs to decode AV1, and so to play
// YouTube's 2K and 4K (#1072).
func ytAV1Requirement() string {
	switch runtime.GOOS {
	case "windows":
		return "显卡需能解码 AV1，并装有 AV1 视频扩展"
	case "darwin":
		return "需要 M3 或更新芯片的 Mac"
	}
	return "需要显卡能解码 AV1"
}

// ytQualities are the heights 固定画质 offers, 自动 first, as the quality
// menu names them.
var ytQualities = []int{0, 2160, 1440, 1080, 720, 480, 360, 240, 144}

// ytSetQuality makes h the height every video starts at, the one playing
// switching to it now (#128).
func (a *app) ytSetQuality(h int) {
	a.ytQuality = h
	if a.yt == nil || a.yt.player == nil || a.yt.player.wantHeight == h {
		return
	}
	yp := a.yt.player
	yp.wantHeight = h
	a.ytLoadWatchAndPlay(yp, yp.at())
}

// ytSetAudioTrack switches the active video's audio track and reloads playback
// at the current position, preserving pause state.
func (a *app) ytSetAudioTrack(trackID string) {
	if a.yt == nil || a.yt.player == nil {
		return
	}
	yp := a.yt.player
	if yp.wantAudioTrackID == trackID || (yp.wantAudioTrackID == "" && yp.curAudioTrackID == trackID) {
		return
	}
	yp.wantAudioTrackID = trackID
	a.ytLoadWatchAndPlay(yp, yp.at())
}

func ytAudioTrackLabel(tr yt.AudioTrack) string {
	if tr.IsOriginal && !ytAudioHasOriginalLabel(tr.Name) {
		return fmt.Sprintf("%s (原声)", tr.Name)
	}
	return tr.Name
}

func ytAudioHasOriginalLabel(name string) bool {
	low := strings.ToLower(name)
	return strings.Contains(low, "original") ||
		strings.Contains(name, "原声") ||
		strings.Contains(name, "原始")
}

// ytPickAV1 is whether a video picks among AV1 formats too: on Windows only
// for 2K and 4K, which need it, so that 自动 and 1080p and below stay on the
// H.264 path Windows has played YouTube on all along.
func ytPickAV1(allowAV1 bool, wantH int) bool {
	return allowAV1 && (runtime.GOOS != "windows" || wantH > 1080)
}
