package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/hub"
	livepkg "douyin/internal/live"
	"douyin/internal/media"
)

var (
	iconLive1x1    = strokeIcon(`<rect x="3" y="5" width="18" height="14" rx="2"/>`)
	iconLive1x2    = strokeIcon(`<rect x="3" y="5" width="8" height="14" rx="1.6"/><rect x="13" y="5" width="8" height="14" rx="1.6"/>`)
	iconLive2x1    = strokeIcon(`<rect x="3" y="4" width="18" height="6.5" rx="1.5"/><rect x="3" y="13.5" width="18" height="6.5" rx="1.5"/>`)
	iconLive1Plus2 = strokeIcon(`<rect x="3" y="4" width="9.5" height="16" rx="1.6"/><rect x="14.5" y="4" width="6.5" height="6.8" rx="1.4"/><rect x="14.5" y="13.2" width="6.5" height="6.8" rx="1.4"/>`)
	iconLive2x2    = strokeIcon(`<rect x="3" y="4" width="8" height="7" rx="1.4"/><rect x="13" y="4" width="8" height="7" rx="1.4"/><rect x="3" y="13" width="8" height="7" rx="1.4"/><rect x="13" y="13" width="8" height="7" rx="1.4"/>`)
	iconSidebar    = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>`)
)

func newLiveCell(idx int) *liveCell {
	return &liveCell{idx: idx, volume: 1, muted: idx > 0, videoFit: "contain", danmakuOn: true}
}

// A room moves between a grid slot and an OS window with its callbacks intact.
type liveCell struct {
	idx int

	channelID  string
	platform   livepkg.Platform
	roomID     string
	realRoomID string
	title      string
	anchor     string
	category   string
	coverURL   string
	state      livepkg.LiveState

	plan      livepkg.StreamPlan
	hasPlan   bool
	qualityID string
	lineID    string

	pl               players
	surface          nativeSurface
	videoFit         string // "contain" or "cover"
	activeURL        string
	activeProto      string // "FLV" or "HLS"
	fallbackStage    int    // Bili line attempt index, otherwise primary FLV / H.264 / HLS
	forceFlvFallback bool   // sticky H.264 preference for current room after primary HEVC failure

	loading   bool
	loadGen   int
	cancel    context.CancelFunc
	errMsg    string
	startedAt time.Time
	healthyAt time.Time

	autoReconnects  int
	lastReconnectAt time.Time

	volume     float64
	muted      bool
	volumeRect ui.Rect
	volumeHeld bool

	paused            bool
	pausedAt          time.Time
	pauseSuspended    bool
	occludedSince     time.Time
	occludedSuspended bool

	danmakuOn   bool
	dm          dmField
	bullets     []dmBullet
	msgSeq      uint64
	messages    []liveChatItem
	chatList    ui.ListState
	chatDraft   string
	chatBox     ui.Handle
	chatSending bool
	chatBody    ui.Rect // the interaction panel's area, where a right swipe puts it away
	chatSwipe   sidebarSwipe
	wsCancel    context.CancelFunc
	wsGen       int
	wsOnline    bool
	wsStatusTxt string

	menuOpen string     // "", "quality", "line", "volume", "dmset"
	hud      hgStageHUD // its bar's auto-hide, as the other players' bars
}

type liveStreamCand struct {
	stage int
	proto string
	url   string
}

func (cell *liveCell) hasRoom() bool {
	return cell != nil && livepkg.IsLivePlatform(cell.platform) && strings.TrimSpace(cell.roomID) != ""
}

func (cell *liveCell) isCover() bool {
	return cell != nil && cell.videoFit == "cover"
}

func (cell *liveCell) displayTitle() string {
	if cell == nil || !cell.hasRoom() {
		return ""
	}
	a := strings.TrimSpace(cell.anchor)
	t := strings.TrimSpace(cell.title)
	switch {
	case a != "" && t != "" && a != t:
		return a + " · " + t
	case a != "":
		return a
	case t != "":
		return t
	default:
		return livePlatformLabel(cell.platform) + " " + cell.roomID
	}
}

func (cell *liveCell) qualityShown() string {
	if cell == nil {
		return "画质"
	}
	for _, q := range cell.plan.Qualities {
		if q.Active && strings.TrimSpace(q.Label) != "" {
			return q.Label
		}
	}
	if len(cell.plan.Qualities) > 0 && strings.TrimSpace(cell.plan.Qualities[0].Label) != "" {
		return cell.plan.Qualities[0].Label
	}
	return "原画"
}

func (cell *liveCell) lineActive(ln livepkg.Line) bool {
	if cell.platform == livepkg.PlatformBili && cell.activeURL != "" && ln.URL != "" {
		return ln.URL == cell.activeURL
	}
	return ln.Active && cell.fallbackStage == 0
}

func (cell *liveCell) lineShown() string {
	if cell == nil {
		return "线路"
	}
	if cell.platform != livepkg.PlatformBili && cell.fallbackStage == 1 {
		return "H.264 备线"
	}
	if cell.platform != livepkg.PlatformBili && cell.fallbackStage == 2 {
		return "HLS 备线"
	}
	for _, ln := range cell.plan.Lines {
		if cell.lineActive(ln) && strings.TrimSpace(ln.Label) != "" {
			return ln.Label
		}
	}
	if len(cell.plan.Lines) > 0 && strings.TrimSpace(cell.plan.Lines[0].Label) != "" {
		return cell.plan.Lines[0].Label
	}
	return "线路"
}

func (cell *liveCell) releaseStreamOnly() {
	if cell == nil {
		return
	}
	if cell.cancel != nil {
		cell.cancel()
		cell.cancel = nil
	}
	cell.loading = false
	cell.loadGen++
	cell.surface.hide()
	cell.surface.player = nil
	cell.pl.close()
	cell.pl = players{}
	cell.healthyAt = time.Time{}
}

func (cell *liveCell) stopDanmaku() {
	if cell == nil {
		return
	}
	cell.wsGen++
	if cell.wsCancel != nil {
		cell.wsCancel()
		cell.wsCancel = nil
	}
	cell.wsOnline = false
	cell.wsStatusTxt = ""
}

func (cell *liveCell) suspendForPause() {
	if cell == nil {
		return
	}
	cell.releaseStreamOnly()
	cell.pauseSuspended = true
}

func (cell *liveCell) suspendForOcclusion() {
	if cell == nil {
		return
	}
	cell.releaseStreamOnly()
	cell.occludedSuspended = true
	cell.clearBullets()
}

func (a *app) liveResumeOccludedCell(cell *liveCell) {
	cell.occludedSuspended = false
	cell.occludedSince = time.Time{}
	if !cell.paused {
		a.liveLoadStreamForCell(cell, false)
	}
	if cell.wsCancel == nil {
		a.liveConnectDanmakuForCell(cell)
	}
}

func (l *liveApp) gridCell(i int) *liveCell {
	if l == nil || i != 0 {
		return nil
	}
	return l.cell
}

func (cell *liveCell) clearBullets() {
	cell.dm = dmField{}
	cell.bullets = nil
}

func (cell *liveCell) clearRoom() {
	if cell == nil {
		return
	}
	cell.releaseStreamOnly()
	cell.stopDanmaku()
	cell.channelID = ""
	cell.platform = ""
	cell.roomID = ""
	cell.realRoomID = ""
	cell.title = ""
	cell.anchor = ""
	cell.category = ""
	cell.coverURL = ""
	cell.state = ""
	cell.plan = livepkg.StreamPlan{}
	cell.hasPlan = false
	cell.qualityID = ""
	cell.lineID = ""
	cell.activeURL = ""
	cell.activeProto = ""
	cell.fallbackStage = 0
	cell.forceFlvFallback = false
	cell.errMsg = ""
	cell.paused = false
	cell.pausedAt = time.Time{}
	cell.pauseSuspended = false
	cell.occludedSince = time.Time{}
	cell.occludedSuspended = false
	cell.clearBullets()
	cell.messages = nil
	cell.chatList = ui.ListState{}
	cell.chatDraft = ""
	cell.chatSending = false
	cell.menuOpen = ""
}

const liveMaxVolume = media.MaxVolumeGain

func (cell *liveCell) applyVolume(gain float64, muted bool) {
	if cell == nil {
		return
	}
	effGain := gain
	if muted {
		effGain = 0
	}
	if cell.pl.live != nil {
		// MyLive streams carry no LoudnessMeta; enabling ScalarLeveler on them
		// applies a static -6 dB headroom cut that halves output volume (#386).
		cell.pl.live.SetLoudnessNorm(false)
		// MyGo holds muted videos under Reduce Motion. Silence the audio
		// with gain alone so visible rooms keep playing (#595).
		cell.pl.live.SetVolume(effGain)
		cell.pl.live.SetMuted(false)
	}
	if cp, ok := cell.pl.vp.(hgClockPlayer); ok {
		cp.SetVolume(effGain)
		cp.SetMuted(false)
	}
}

// --- Single-room audio routing and stage actions ---

func (a *app) liveEffectiveCellMuted(l *liveApp, slotIdx int) bool {
	if l == nil || l.cell == nil {
		return true
	}
	return a.muted || a.volume <= 0.001 || l.cell.volume <= 0.001
}

func (a *app) liveEffectiveCellGain(l *liveApp, slotIdx int) (float64, bool) {
	if a.liveEffectiveCellMuted(l, slotIdx) {
		return 0, true
	}
	return max(0, min(liveMaxVolume, a.volume*l.cell.volume)), false
}

func (a *app) liveGainForCell(cell *liveCell) (float64, bool) {
	return a.liveEffectiveCellGain(a.ml, 0)
}

func (a *app) livePlayStream(cell *liveCell) {
	volumeNow.Store(a.loudness())
	cell.pl.vp.Play()
	cell.applyVolume(a.liveGainForCell(cell))
	if cell.pl.live != nil {
		cell.pl.live.Play()
	}
}

func (a *app) liveApplyVolume() {
	l := a.ml
	if l == nil || l.cell == nil {
		return
	}
	gain, muted := a.liveEffectiveCellGain(l, 0)
	l.cell.applyVolume(gain, muted)
}

func (a *app) liveCellIsOccluded(l *liveApp, slotIdx int) bool {
	return l == nil || l.modeSuspended || l.cell == nil
}

func (l *liveApp) focusedPlaySlot() int { return 0 }

func (a *app) livePlaying() bool {
	l := a.ml
	return l != nil && l.cell != nil && l.cell.hasRoom()
}

func (a *app) liveAnyCellPlaying() bool {
	l := a.ml
	if l == nil || l.cell == nil {
		return false
	}
	vp := l.cell.pl.vp
	return vp != nil && vp.Playing()
}

func (a *app) liveExitFullScreen() {
	a.setFullScreen(false)
}

func (a *app) liveToggleFullScreen() {
	if a.fullScreen() {
		a.liveExitFullScreen()
		return
	}
	if a.livePlaying() {
		a.setFullScreen(true)
	}
}

func (l *liveApp) showsDanmaku(cell *liveCell) bool {
	return l != nil && cell != nil && l.danmakuOn && cell.danmakuOn
}

func (a *app) liveToggleDanmakuForCell(cell *liveCell) {
	if cell == nil || !cell.hasRoom() {
		return
	}
	l := a.ml
	cell.danmakuOn = !l.showsDanmaku(cell)
	if !cell.danmakuOn {
		cell.clearBullets()
	} else {
		l.danmakuOn = true
	}
}

func (a *app) liveSetAllDanmaku(on bool) {
	l := a.ensureLive()
	l.danmakuOn = on
	if l.cell != nil {
		l.cell.danmakuOn = on
		if !on {
			l.cell.clearBullets()
		}
	}
}

func (a *app) liveNudgeCellVolume(slotIdx int, d float64) {
	if a.ml == nil || !a.ml.cell.hasRoom() {
		return
	}
	v := min(1, max(0, math.Round((a.volume+d)*100)/100))
	a.setVolume(v, v <= 0.001)
	a.toast = fmt.Sprintf("音量 %d%%", int(math.Round(v*100)))
}

func (a *app) liveAuthTarget(l *liveApp) livepkg.Platform {
	if l != nil && l.cell != nil && l.cell.hasRoom() && !a.livePlatformLoggedIn(l, l.cell.platform) {
		return l.cell.platform
	}
	return ""
}

func (a *app) liveToggleFocusedMute() {
	a.shellToggleMute()
}

func (a *app) liveToggleCellPlay(slotIdx int) {
	a.liveTogglePlayForCell(a.ensureLive().cell)
}

func (a *app) liveTogglePlayForCell(cell *liveCell) {
	if cell == nil || !cell.hasRoom() {
		return
	}
	now := a.clockNow()
	if cell.paused {
		wasPauseSuspended := cell.pauseSuspended
		pausedDur := time.Duration(0)
		if !cell.pausedAt.IsZero() {
			pausedDur = now.Sub(cell.pausedAt)
		}
		cell.paused = false
		cell.pausedAt = time.Time{}
		cell.pauseSuspended = false

		if wasPauseSuspended || cell.pl.vp == nil {
			if pausedDur > livePauseRefreshAfter || !cell.hasPlan {
				a.liveLoadStreamForCell(cell, false)
			} else {
				a.liveOpenPlanForCell(cell, cell.fallbackStage)
			}
			if cell.wsCancel == nil {
				a.liveConnectDanmakuForCell(cell)
			}
			return
		}
		a.livePlayStream(cell)
		return
	}

	cell.paused = true
	cell.pausedAt = now
	if cell.pl.vp != nil {
		cell.pl.vp.Pause()
	}
	if cell.pl.live != nil {
		cell.pl.live.Pause()
	}
}

func (a *app) liveToggleFocusedPlay() {
	l := a.ensureLive()
	a.liveToggleCellPlay(0)
	_ = l
}

func (a *app) liveReloadForCell(cell *liveCell) {
	if cell == nil || !cell.hasRoom() {
		return
	}
	cell.paused = false
	cell.pausedAt = time.Time{}
	cell.pauseSuspended = false
	cell.occludedSuspended = false
	cell.occludedSince = time.Time{}
	a.liveLoadStreamForCell(cell, true)
	a.liveConnectDanmakuForCell(cell)
}

// --- Opening Rooms, Stream Fallback & Danmaku Lifecycle ---

func (a *app) livePlayChannelInSlot(slotIdx int, ch livepkg.Channel) {
	l := a.ensureLive()
	st, _ := l.roomStatus(ch)
	title := st.Title
	anchor := firstNonEmptyStr(ch.Name, st.Anchor)
	cover := st.Cover
	a.liveOpenRoomInSlot(slotIdx, ch.Platform, ch.RoomID, title, anchor, cover, ch.ID)
}

func (a *app) liveOpenRoomInSlot(slotIdx int, platform livepkg.Platform, roomID, title, anchor, cover, channelID string) {
	l := a.ensureLive()
	if !livepkg.IsLivePlatform(platform) || strings.TrimSpace(roomID) == "" {
		return
	}
	a.liveOpenRoomForCell(l.cell, platform, roomID, title, anchor, cover, channelID)
}

func (a *app) liveOpenRoomForCell(cell *liveCell, platform livepkg.Platform, roomID, title, anchor, cover, channelID string) {
	l := a.ml
	sameRoom := cell.platform == platform && strings.EqualFold(cell.roomID, strings.TrimSpace(roomID))
	cell.releaseStreamOnly()
	cell.stopDanmaku()

	if channelID == "" {
		if sub, ok := l.isChannelSubscribed(platform, roomID); ok {
			channelID = sub.ID
			if anchor == "" {
				anchor = sub.Name
			}
		}
	}

	cell.channelID = channelID
	cell.platform = platform
	cell.roomID = strings.TrimSpace(roomID)
	cell.realRoomID = ""
	if title != "" || !sameRoom {
		cell.title = title
	}
	if anchor != "" || !sameRoom {
		cell.anchor = anchor
	}
	if cover != "" || !sameRoom {
		cell.coverURL = cover
	}
	if !sameRoom {
		cell.category = ""
		cell.state = livepkg.StateUnknown
		cell.plan = livepkg.StreamPlan{}
		cell.hasPlan = false
		cell.qualityID = ""
		cell.lineID = ""
		cell.activeURL = ""
		cell.activeProto = ""
		cell.fallbackStage = 0
		cell.forceFlvFallback = false
		cell.clearBullets()
		cell.messages = nil
		cell.chatList = ui.ListState{}
		cell.chatDraft = ""
		cell.chatSending = false
	}
	cell.errMsg = ""
	cell.paused = false
	cell.pausedAt = time.Time{}
	cell.pauseSuspended = false
	cell.occludedSince = time.Time{}
	cell.occludedSuspended = false
	cell.startedAt = a.clockNow()
	cell.autoReconnects, cell.lastReconnectAt = 0, time.Time{}
	cell.menuOpen = ""

	a.recordItem(hub.Item{
		Source:    hub.Live,
		ID:        liveEncodeHubID(cell.platform, cell.roomID),
		Title:     firstNonEmptyStr(cell.title, cell.anchor, livePlatformLabel(cell.platform)+" "+cell.roomID),
		Author:    cell.anchor,
		Cover:     cell.coverURL,
		Live:      true,
		WatchedAt: a.clockNow(),
	})

	a.liveLoadStreamForCell(cell, false)
	a.liveConnectDanmakuForCell(cell)
}

func buildLiveStreamCandidates(plan livepkg.StreamPlan, minStage int, forceFlvFallback bool) []liveStreamCand {
	var out []liveStreamCand
	seen := map[string]bool{}
	add := func(stage int, proto, u string) {
		u = strings.TrimSpace(u)
		if u == "" || stage < minStage || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, liveStreamCand{stage: stage, proto: proto, url: u})
	}
	if plan.Platform == livepkg.PlatformBili && len(plan.Lines) > 0 {
		// Preserve the selected line, then try the remaining formats and CDNs.
		stage := 0
		for _, active := range []bool{true, false} {
			for _, ln := range plan.Lines {
				if ln.Active == active && ln.URL != "" {
					add(stage, strings.ToUpper(ln.Protocol), ln.URL)
					stage++
				}
			}
		}
		if stage > 0 {
			return out
		}
	}
	startPrimary := !forceFlvFallback || strings.TrimSpace(plan.FlvFallbackURL) == ""
	if startPrimary {
		add(0, "FLV", plan.FlvURL)
	}
	add(1, "FLV", plan.FlvFallbackURL)
	add(2, "HLS", plan.HlsURL)
	if len(out) == 0 {
		for _, ln := range plan.Lines {
			if ln.Active && ln.URL != "" {
				proto := "FLV"
				if strings.EqualFold(ln.Protocol, "hls") || strings.Contains(strings.ToLower(ln.URL), ".m3u8") {
					proto = "HLS"
				}
				add(0, proto, ln.URL)
			}
		}
	}
	return out
}

func liveSupportsHEVC() bool {
	return runtime.GOOS != "windows" && media.SupportsHEVCHardware()
}

func (a *app) openLiveStreamDefault(ctx context.Context, rawURL string, opts media.StreamOptions, native bool) (players, error) {
	var pl players
	var err error
	// Live streams have no LoudnessMeta; keep loudness levelling off at open so
	// ScalarLeveler never starts playback with a -6 dB attenuation (#386).
	opts.LoudnessNorm = false
	if native {
		pl.live, err = media.OpenNativeWithOptions(ctx, rawURL, opts, false)
	} else {
		pl.live, err = media.OpenLiveWithOptions(ctx, rawURL, opts)
	}
	if err != nil {
		return players{}, err
	}
	stream := pl.live
	stop := context.AfterFunc(ctx, func() { stream.Close() })
	newPlayer := newStreamPlayer
	if native {
		newPlayer = newNativePlayer
	}
	vp, err := newPlayer(stream, false)
	stop()
	if err == nil && vp != nil {
		vp.room = true
		pl.vp = vp
		err = ctx.Err()
	} else if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		pl.close()
		return players{}, err
	}
	return pl, nil
}

func (a *app) liveLoadStreamForCell(cell *liveCell, resetFallback bool) {
	if !cell.hasRoom() || a.ml.service() == nil {
		return
	}
	if resetFallback {
		cell.autoReconnects, cell.lastReconnectAt = 0, time.Time{}
		cell.forceFlvFallback = false
		cell.fallbackStage = 0
	}
	a.liveStartStream(cell, nil)
}

// liveOpenCellPlanStream opens an already-resolved StreamPlan starting from minStage
// (used for fast pause<=60s resume and runtime HEVC->H.264->HLS decoder error fallback).

func (a *app) liveOpenPlanForCell(cell *liveCell, minStage int) bool {
	if !cell.hasRoom() || !cell.hasPlan {
		return false
	}
	cands := buildLiveStreamCandidates(cell.plan, minStage, cell.forceFlvFallback)
	if len(cands) == 0 {
		return false
	}
	a.liveStartStream(cell, cands)
	return true
}

// A nil candidate list requests a fresh plan. Cached retries share the same
// cancellation, error reporting and playback setup with the first attempt.
func (a *app) liveStartStream(cell *liveCell, cands []liveStreamCand) {
	l := a.ml
	svc, plan := l.service(), cell.plan
	resolve := cands == nil
	cell.releaseStreamOnly()
	ctx, cancel := context.WithCancel(context.Background())
	cell.cancel = cancel
	cell.loading = true
	cell.errMsg = ""

	gen := cell.loadGen
	req := livepkg.StreamRequest{
		Platform:     cell.platform,
		RoomID:       cell.roomID,
		QualityID:    cell.qualityID,
		LineID:       cell.lineID,
		AutoHighest:  cell.qualityID == "" && l.autoHighest,
		SupportsHEVC: !cell.forceFlvFallback && liveSupportsHEVC(),
	}
	forceFallback := cell.forceFlvFallback
	hc := l.mediaClient
	native := a.win != nil && media.NativeAvailable
	openFn := a.openLiveStream
	if openFn == nil {
		openFn = a.openLiveStreamDefault
	}

	go func() {
		var err error
		if resolve {
			rctx, rcancel := context.WithTimeout(ctx, 15*time.Second)
			plan, err = svc.ResolveStream(rctx, req)
			rcancel()
			cands = buildLiveStreamCandidates(plan, 0, forceFallback)
		}
		var pl players
		var picked liveStreamCand
		if err == nil && plan.State != livepkg.StateOffline {
			headers := make(map[string]string, len(plan.Headers)+2)
			for k, v := range plan.Headers {
				headers[k] = v
			}
			if plan.Referer != "" && headers["Referer"] == "" {
				headers["Referer"] = plan.Referer
			}
			if headers["User-Agent"] == "" {
				headers["User-Agent"] = livepkg.DesktopUA
			}
			opts := media.StreamOptions{Headers: headers, Client: hc}
			err = fmt.Errorf("当前房间暂无可用直播流")
			for i, cand := range cands {
				if ctx.Err() != nil {
					err = ctx.Err()
					break
				}
				attemptCtx := ctx
				var attemptCancel context.CancelFunc
				if i < len(cands)-1 {
					attemptCtx, attemptCancel = context.WithTimeout(ctx, 10*time.Second)
				}
				p, perr := openFn(attemptCtx, cand.url, opts, native)
				if attemptCancel != nil {
					attemptCancel()
				}
				if perr == nil {
					pl = p
					picked = cand
					err = nil
					break
				}
				if ctx.Err() == nil {
					log.Printf("mylive: open %s:%s stage %d (%s) failed: %v", req.Platform, req.RoomID, cand.stage, cand.proto, perr)
				}
				err = perr
			}
		}

		a.post(func() {
			if a.ml != l || cell.loadGen != gen || ctx.Err() != nil {
				pl.close()
				cancel()
				return
			}
			cell.loading = false
			cell.cancel = nil
			cancel()

			if resolve {
				a.liveUpdatePlan(cell, plan)
			}
			if plan.State == livepkg.StateOffline {
				pl.close()
				cell.errMsg = ""
				return
			}
			if err != nil {
				pl.close()
				cell.errMsg = err.Error()
				return
			}

			cell.pl = pl
			cell.activeURL = picked.url
			cell.activeProto = picked.proto
			cell.fallbackStage = picked.stage
			if plan.Platform != livepkg.PlatformBili && picked.stage >= 1 && strings.TrimSpace(plan.FlvURL) != "" {
				cell.forceFlvFallback = true
			}
			cell.errMsg = ""
			cell.healthyAt = time.Time{}

			if cell.paused {
				cell.pl.pause()
				return
			}
			a.livePlayStream(cell)
		})
	}()
}

func (a *app) liveUpdatePlan(cell *liveCell, plan livepkg.StreamPlan) {
	l := a.ml
	cell.plan = plan
	cell.hasPlan = true
	if plan.RealRoomID != "" {
		cell.realRoomID = plan.RealRoomID
	}
	if plan.Title != "" {
		cell.title = plan.Title
	}
	if plan.Anchor != "" {
		cell.anchor = plan.Anchor
	}
	if plan.Category != "" {
		cell.category = plan.Category
	}
	if plan.State != "" {
		cell.state = plan.State
	}

	if l.statuses != nil && cell.channelID != "" {
		prev := l.statuses[cell.channelID]
		if plan.Title != "" {
			prev.Title = plan.Title
		}
		if plan.Anchor != "" {
			prev.Anchor = plan.Anchor
		}
		if plan.Category != "" {
			prev.Category = plan.Category
		}
		if plan.State != "" {
			prev.State = plan.State
		}
		prev.Platform = cell.platform
		prev.RoomID = cell.roomID
		prev.CheckedAt = a.clockNow()
		l.statuses[cell.channelID] = prev
	}

	a.recordItem(hub.Item{
		Source:    hub.Live,
		ID:        liveEncodeHubID(cell.platform, cell.roomID),
		Title:     firstNonEmptyStr(cell.title, cell.anchor, livePlatformLabel(cell.platform)+" "+cell.roomID),
		Author:    cell.anchor,
		Cover:     cell.coverURL,
		Live:      true,
		WatchedAt: a.clockNow(),
	})
}

// A maximized video can hide a different room whose chat is still on screen.
func (a *app) liveChatSelected(slotIdx int) bool {
	return a.mode == modeLive && a.ml.chatOpen && a.ml.focusedPlaySlot() == slotIdx
}

func (a *app) liveConnectCellDanmaku(slotIdx int) {
	a.liveConnectDanmakuForCell(a.ml.gridCell(slotIdx))
}

func (a *app) liveConnectDanmakuForCell(cell *liveCell) {
	l := a.ml
	svc := l.service()
	if cell == nil || svc == nil {
		return
	}
	cell.stopDanmaku()
	if !cell.hasRoom() || l.modeSuspended || cell.occludedSuspended {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	cell.wsCancel = cancel
	cell.wsGen++
	gen := cell.wsGen
	cell.wsOnline = false
	cell.wsStatusTxt = "连接中…"
	plat, rid := cell.platform, cell.roomID

	statusCtx := livepkg.WithDanmakuStatus(ctx, func(online bool, err error) {
		if err != nil && ctx.Err() == nil {
			log.Printf("live: danmaku %s:%s disconnected: %v", plat, rid, err)
		}
		a.post(func() {
			if a.ml != l || cell.wsGen != gen || ctx.Err() != nil {
				return
			}
			cell.wsOnline = online
			if online {
				cell.wsStatusTxt = "弹幕已连接"
			} else if err != nil {
				cell.wsStatusTxt = "弹幕重连中…"
			}
		})
	})

	go func() {
		err := svc.ConnectDanmaku(statusCtx, plat, rid, func(msg livepkg.DanmakuMsg) {
			a.post(func() {
				if a.ml != l || cell.wsGen != gen || ctx.Err() != nil {
					return
				}
				if !cell.wsOnline {
					cell.wsOnline = true
					cell.wsStatusTxt = "弹幕已连接"
				}
				a.liveHandleDanmakuForCell(cell, msg)
			})
		})
		if err != nil && ctx.Err() == nil {
			log.Printf("live: danmaku %s:%s failed: %v", plat, rid, err)
		}
		a.post(func() {
			if a.ml == l && cell.wsGen == gen {
				cell.wsOnline = false
				if err != nil && ctx.Err() == nil {
					cell.wsStatusTxt = "弹幕未连接"
				} else {
					cell.wsStatusTxt = ""
				}
			}
		})
	}()
}

func (a *app) liveHandleDanmakuForCell(cell *liveCell, msg livepkg.DanmakuMsg) {
	l := a.ml
	if cell == nil {
		return
	}
	txt := strings.TrimSpace(msg.Text)
	if txt == "" {
		return
	}
	cell.msgSeq++
	kind := liveChatMessage
	badge := livePlatformLabel(cell.platform)
	if msg.SuperChat {
		kind = liveChatSuperChat
		badge = "[SC]"
		if msg.Price > 0 {
			badge = fmt.Sprintf("[SC ¥%d]", msg.Price)
		}
		// The Douyu and Bilibili adapters already prepend this tag.
		txt = strings.TrimSpace(strings.TrimPrefix(txt, badge))
	}
	cell.messages = append(cell.messages, liveChatItem{
		Key:   cell.msgSeq,
		Kind:  kind,
		User:  msg.User,
		Badge: badge,
		BadgeColor: uint32(livePlatformColor(cell.platform).R)<<16 |
			uint32(livePlatformColor(cell.platform).G)<<8 |
			uint32(livePlatformColor(cell.platform).B),
		Text:  txt,
		Color: msg.Color,
		Price: float64(msg.Price),
	})
	if len(cell.messages) > liveMaxCellMessages {
		cell.messages = cell.messages[len(cell.messages)-liveMaxCellMessages:]
	}
	if !l.showsDanmaku(cell) || cell.occludedSuspended {
		return
	}
	if cell.startedAt.IsZero() {
		cell.startedAt = a.clockNow()
	}
	at := max(0, a.clockNow().Sub(cell.startedAt))
	mode := msg.Mode
	if mode == 0 {
		mode = dmModeScroll
	}

	b := dmBullet{
		At:    at,
		Text:  txt,
		Color: msg.Color,
		Mode:  mode,
		Seq:   cell.msgSeq,
	}
	if msg.SuperChat {
		if user := strings.TrimSpace(msg.User); user != "" {
			b.Text = user + "：" + b.Text
		}
		b.Text = badge + " " + b.Text
		if normalizeDanmakuColor(b.Color) == 0 {
			b.Color = 0xffd43b
		}
	}
	cell.bullets = append(cell.bullets, b)
	if drop := len(cell.bullets) - liveMaxCellMessages; drop > 0 {
		for _, old := range cell.bullets[:drop] {
			cell.dm.drop(old)
		}
		cell.bullets = slices.Delete(cell.bullets, 0, drop)
		flightDur := cell.dm.flight
		if flightDur <= 0 {
			flightDur = a.dmVideoFlight()
		}
		cell.dm.prune(at, flightDur)
	}
}

func (a *app) liveCellFly(cell *liveCell, w, h float32, late time.Duration, pt dmPointer) ([]dmFlying, time.Duration) {
	if cell == nil || cell.startedAt.IsZero() || a.ml == nil || !a.ml.showsDanmaku(cell) {
		return nil, -1
	}
	t := max(0, a.clockNow().Sub(cell.startedAt)-late)
	return flyDanmakuBullets(a, &cell.dm, cell.bullets, t, w, h, pt)
}

func (a *app) liveSendDanmakuForCell(cell *liveCell) {
	l := a.ml
	svc := l.service()
	if cell == nil || svc == nil {
		return
	}
	txt := strings.TrimSpace(cell.chatDraft)
	if txt == "" || cell.chatSending || !cell.hasRoom() || !svc.CanSendDanmaku(cell.platform) {
		return
	}
	cell.chatSending = true
	plat, rid := cell.platform, cell.roomID

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := svc.SendDanmaku(ctx, plat, rid, txt)
		cancel()
		a.post(func() {
			if a.ml != l || cell.platform != plat || cell.roomID != rid {
				return
			}
			cell.chatSending = false
			if err != nil {
				a.toast = "发送弹幕失败：" + err.Error()
				return
			}
			cell.chatDraft = ""
			a.liveHandleDanmakuForCell(cell, livepkg.DanmakuMsg{
				Platform: plat,
				User:     "我",
				Text:     txt,
				Color:    0x10b981,
				At:       a.clockNow(),
			})
		})
	}()
}

// --- Frame Lifecycle Tick (Polling, Pause>10s Suspend, Occluded+Muted>8s Suspend, Fallback) ---

func (a *app) liveTick(c *ui.Context) {
	l := a.ml
	if l == nil {
		return
	}
	now := a.clockNow()

	// 1. Background 90s CheckStatuses polling while active and follows non-empty.
	if !l.modeSuspended && l.follows != nil && len(l.follows.List()) > 0 && !l.checking {
		if l.lastCheckAt.IsZero() {
			l.lastCheckAt = now
		}
		elapsed := now.Sub(l.lastCheckAt)
		if elapsed >= liveStatusPollEvery {
			a.liveRefreshStatuses()
		} else if c != nil {
			c.After(liveStatusPollEvery - elapsed)
		}
	}

	if l.cell != nil && l.cell.hasRoom() {
		a.liveTickCell(c, l.cell, now)
	}
}

func (a *app) liveTickCell(c *ui.Context, cell *liveCell, now time.Time) {
	if s, ok := cell.pl.vp.(*streamPlayer); ok {
		s.update()
	}
	a.liveCheckCell(c, cell, now)
}

const liveMaxReconnects = 3

// The background player loop also calls this after advancing the stream.
func (a *app) liveCheckCell(c *ui.Context, cell *liveCell, now time.Time) {
	reconnect := false
	if cell.pl.vp != nil {
		if verr := cell.pl.vp.Err(); verr != nil && !cell.loading {
			if cell.errMsg != verr.Error() {
				log.Printf("mylive: %s:%s stage %d (%s) playback error: %v", cell.platform, cell.roomID, cell.fallbackStage, cell.activeProto, verr)
			}
			// Bili has alternate CDNs even after startup. Other platforms
			// use these stages for initial codec negotiation only.
			if cell.platform == livepkg.PlatformBili || cell.healthyAt.IsZero() || now.Sub(cell.healthyAt) < 8*time.Second {
				if cell.platform != livepkg.PlatformBili && cell.fallbackStage == 0 {
					cell.forceFlvFallback = true
				}
				if a.liveOpenPlanForCell(cell, cell.fallbackStage+1) {
					return
				}
				reconnect = cell.autoReconnects > 0
			} else {
				reconnect = true
			}
			cell.errMsg = verr.Error()
		} else if !cell.paused && cell.pl.vp.Playing() && videoPictureReady(cell.pl.vp) {
			if cell.healthyAt.IsZero() {
				cell.healthyAt = now
			} else if cell.autoReconnects > 0 && now.Sub(cell.healthyAt) >= 15*time.Second {
				cell.autoReconnects, cell.lastReconnectAt = 0, time.Time{}
			}
		} else {
			cell.healthyAt = time.Time{}
		}
	} else if cell.autoReconnects > 0 && cell.errMsg != "" && !cell.loading {
		// A failed resolve or open leaves no player to report the error.
		reconnect = true
	}
	if reconnect && !cell.paused && !cell.occludedSuspended && cell.autoReconnects < liveMaxReconnects {
		if wait := 3*time.Second - now.Sub(cell.lastReconnectAt); wait <= 0 {
			cell.autoReconnects++
			cell.lastReconnectAt = now
			log.Printf("mylive: reconnect %s:%s attempt %d: %v", cell.platform, cell.roomID, cell.autoReconnects, cell.errMsg)
			cell.forceFlvFallback = false
			cell.fallbackStage = 0
			a.liveLoadStreamForCell(cell, false)
			return
		} else if c != nil {
			c.After(wait)
		}
	}

	// Manual pause > 10s -> release stream to drop bandwidth/GPU to 0.
	if cell.paused && !cell.pauseSuspended && (cell.pl.vp != nil || cell.loading) {
		if cell.pausedAt.IsZero() {
			cell.pausedAt = now
		}
		wait := livePauseSuspendAfter - now.Sub(cell.pausedAt)
		if wait <= 0 {
			cell.suspendForPause()
		} else if c != nil {
			c.After(wait)
		}
	}

	l, i := a.ml, 0
	// A hidden, muted stream can sleep even while its chat is selected.
	occluded := a.liveCellIsOccluded(l, i)
	effMuted := a.liveEffectiveCellMuted(l, i)
	if occluded {
		cell.surface.hide()
		cell.surface.player = nil
	}
	if occluded && effMuted && !cell.paused {
		if !cell.occludedSuspended {
			if cell.occludedSince.IsZero() {
				cell.occludedSince = now
			}
			wait := liveOccludeGrace - now.Sub(cell.occludedSince)
			if wait <= 0 {
				cell.suspendForOcclusion()
			} else if c != nil {
				c.After(wait)
			}
		}
		if cell.occludedSuspended {
			selected := a.liveChatSelected(i)
			if selected && cell.wsCancel == nil {
				a.liveConnectCellDanmaku(i)
			} else if !selected && cell.wsCancel != nil {
				cell.stopDanmaku()
			}
		}
	} else if cell.occludedSuspended {
		a.liveResumeOccludedCell(cell)
	} else {
		cell.occludedSince = time.Time{}
	}
}

// --- 单直播间触屏舞台 ---

func (a *app) liveTopRight(c *ui.Context) {
	l := a.ml
	if l == nil {
		return
	}
	loggedCnt := a.liveLoggedInCount(l)
	btn := ui.ButtonBase(c.Key("live-top-auth")).Height(32).PaddingX(11).Gap(6).Radius(16).
		AlignItems(ui.Center).FocusRing(false).Label(tl("直播账号"))
	on := l.auth.open
	btn.Background(onOff(on || btn.Hovered(), pal.pillHoverBg, pal.pillBg)).
		Border(1, onOff(on || loggedCnt > 0, pal.accent.Alpha(0.5), pal.pillBorder)).Children(func() {
		ui.Icon(c, iconUser).Size(14, 14).TextColor(onOff(loggedCnt > 0, pal.accent, pal.text))
		label := onOff(loggedCnt > 0, fmt.Sprintf("账号 %d/4", loggedCnt), "登录原画")
		ui.Text(c, tl(label)).FontSize(12.5).FontWeight(500).TextColor(pal.text).SingleLine()
	})
	if btn.Clicked() {
		a.liveOpenAuthDialog(a.liveAuthTarget(l))
	}
}

func (a *app) liveView(c *ui.Context) {
	l := a.ensureLive()
	a.liveEnsureActiveLoaded()

	cell := l.cell
	modalBlock := a.settingsOpen || a.upd.dialogOpen || a.hubUI.open ||
		a.picViewer.open || a.liveAuthShowsWebView()
	cell.surface.begin(a.win)
	cell.surface.off = modalBlock || a.liveCellIsOccluded(l, 0) || cell.paused && cell.pauseSuspended
	defer cell.surface.end()

	a.liveTick(c)

	hasNativeHole := !cell.surface.off && nativePlayer(cell.pl.vp)
	root := ui.Box(c.Key("live-root")).Fill()
	if !hasNativeHole {
		root.Background(pal.bg)
	}
	root.Children(func() {
		if (a.theater || a.fullScreen()) && a.livePlaying() {
			a.liveStageRow(c, l)
			return
		}
		a.topRight(c)
		ui.Column(c.Key("live-shell")).Fill().Children(func() {
			a.liveTopBar(c, l)
			ui.Box(c).Height(1).Background(pal.hairline)
			ui.Row(c.Key("live-body")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				if !l.sidebarCollapsed {
					a.liveSidebar(c, l)
					ui.Box(c).Width(1).Background(pal.hairline)
				}
				a.liveStageRow(c, l)
			})
		})
	})
}

func (a *app) liveTopBar(c *ui.Context, l *liveApp) {
	w, _ := a.roomSize(c)
	right := float32(8)
	if a.topRightX > 0 {
		right = max(right, w-a.topRightX+8)
	}
	ui.Row(c.Key("live-topbar")).Height(topBarHeight).Padding(0, right, 0, brandBarLeft()).Gap(8).AlignItems(ui.Center).
		Background(pal.bg).DragWindow().Children(func() {
		a.topLeft(c, "live-top-left", func() {
			a.brandSwitcher(c)
			sbLbl := onOff(l.sidebarCollapsed, "展开订阅栏", "收起订阅栏")
			sbBtn := ui.ButtonBase(c.Key("live-toggle-sidebar")).Size(30, 30).Radius(8).Center().
				FocusRing(false).Label(tl(sbLbl)).Tooltip(tl(sbLbl))
			if !l.sidebarCollapsed || sbBtn.Hovered() {
				sbBtn.Background(onOff(sbBtn.Hovered(), pal.hover, pal.pillBg))
			}
			sbBtn.Children(func() {
				ui.Icon(c, iconSidebar).Size(15, 15).TextColor(onOff(!l.sidebarCollapsed, pal.accent, pal.muted))
			})
			if sbBtn.Clicked() {
				l.sidebarCollapsed = !l.sidebarCollapsed
			}
		})
		if cell := l.cell; cell.hasRoom() {
			ui.Row(c.Key("live-now-playing")).Height(30).PaddingX(10).Gap(6).Radius(8).AlignItems(ui.Center).
				Background(pal.pillBg).Border(1, pal.pillBorder).Shrink(1).MinWidth(0).Children(func() {
				livePlatformBadge(c, cell.platform, 16)
				ui.Text(c, tl(cell.displayTitle())).FontSize(12.5).FontWeight(600).TextColor(pal.text).SingleLine().Shrink(1).MinWidth(0)
			})
		}
	})
}

func (a *app) liveStageRow(c *ui.Context, l *liveApp) {
	immersive := (a.theater || a.fullScreen()) && a.livePlaying()
	pad := onOff(immersive, float32(0), 6)
	gap := onOff(immersive, float32(0), 6)
	ui.Row(c.Key("live-stage-row")).Grow(1).MinWidth(0).MinHeight(0).Padding(pad).Gap(gap).AlignItems(ui.Stretch).Children(func() {
		a.liveShellStage(c, l)
		if l.chatOpen && l.cell.hasRoom() {
			a.liveCellChat(c, l, l.cell, func() { l.chatOpen = false })
		}
	})
}

func (a *app) liveTouchPlayer(cell *liveCell, picture ui.Element) touchPlayer {
	return touchPlayer{
		picture: picture,
		toggle:  func() { a.liveTogglePlayForCell(cell) },
		paused:  func() bool { return cell.paused },
		bar:     func() bool { return cell.hud.visible },
		setBar:  cell.hud.setShown,
		tap: func(x, y float32) bool {
			return a.tapDanmakuField(&cell.dm, x, y)
		},
	}
}

func (a *app) liveShellStage(c *ui.Context, l *liveApp) {
	cell := l.cell
	stage := ui.Box(c.Key("live-stage")).Grow(1).MinWidth(0).MinHeight(0).Clip().Radius(onOff((a.theater || a.fullScreen()) && cell.hasRoom(), float32(0), 10))
	if !cell.hasRoom() {
		stage.Background(pal.raised).Children(func() {
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).Padding(24).Children(func() {
				ui.Icon(c, iconLive1x1).Size(42, 42).TextColor(pal.faint)
				ui.Text(c, tl("从左侧订阅或搜索选择直播间")).FontSize(14).FontWeight(600).TextColor(pal.text)
				ui.Text(c, tl("支持虎牙、斗鱼、B站与抖音直播")).FontSize(12.5).TextColor(pal.muted)
			})
		})
		return
	}
	stage.Background(ui.RGB(10, 12, 18))
	stage.Children(func() {
		picture := ui.Box(c.Key("live-picture")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		picture.HandleInput(func(ev ui.InputEvent) bool {
			if a.shell.locked {
				return true
			}
			if a.fingerInput(ev) {
				return true
			}
			if d, ok := wheelVolume(ev); ok {
				a.liveNudgeCellVolume(0, d)
				return true
			}
			return false
		})
		a.touchUpdate(c, a.liveTouchPlayer(cell, picture))

		bounds := stage.Bounds()
		now := c.Now()
		px, py, over := stage.PointerPosition()
		if px != a.shell.lastPx || py != a.shell.lastPy {
			if !a.touch.on {
				a.shell.barHidden = false
			}
			a.shell.lastPx, a.shell.lastPy = px, py
		}
		overBar := over && bounds.H > 0 && py >= bounds.H-72
		pinned := cell.paused || cell.loading || cell.errMsg != "" || cell.state == livepkg.StateOffline ||
			l.chatOpen || a.shell.anyPanel() || a.shell.sliderDragging || a.shell.descOpen ||
			c.Focused(cell.chatBox) || cell.chatSending || overBar
		wantControls, hideIn := cell.hud.want(now, px, py, over, pinned)
		if a.shell.barHidden {
			wantControls, hideIn = false, 0
		}
		a.clearStage = true
		cell.hud.visible = wantControls
		if hideIn > 0 {
			c.After(hideIn)
		}
		alpha := stage.AnimateTo("live-controls-alpha", onOff(wantControls, float32(1), float32(0)), ui.Animation{Duration: 200 * time.Millisecond})
		if !wantControls {
			stage.Cursor(ui.CursorNone)
			picture.Cursor(ui.CursorNone)
		}

		picture.Children(func() {
			cell.surface.background(c, ui.RGB(10, 12, 18))
			if cell.pl.vp != nil {
				fit := onOff(cell.isCover(), ui.Cover, ui.Contain)
				cell.surface.video(c, cell.pl.vp, cell.isCover(), stage, 0).Fill().Fit(fit)
			} else if cell.state == livepkg.StateLive && !cell.loading && cell.errMsg == "" && !cell.paused {
				pCol := livePlatformColor(cell.platform)
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					Gradient(pCol.Alpha(0.22), ui.RGBA(8, 10, 16, 0.92), 145)
			}
			ready := videoPictureReady(cell.pl.vp)
			showCover := !ready || cell.pauseSuspended || cell.state == livepkg.StateOffline
			if showCover && cell.coverURL != "" && l.img != nil {
				if bmp := l.img.getSized(cell.coverURL, coverEdge); bmp != nil {
					a := float32(0.55)
					if cell.pl.vp != nil && !cell.paused && !cell.loading && cell.state == livepkg.StateLive {
						a = 0.94
					}
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Opacity(a)
				}
			}
			waitingPicture := cell.pl.vp != nil && !cell.paused && cell.errMsg == "" && cell.state != livepkg.StateOffline && !ready
			if l.showsDanmaku(cell) && cell.state != livepkg.StateOffline && !cell.paused {
				ui.Box(c.Key("live-dm-wrap")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Children(func() {
					a.paintDanmakuLayer(c, "live-dm", true, func(w, h float32, late time.Duration, pt dmPointer) ([]dmFlying, time.Duration) {
						if overBar || cell.hud.overlayHovered {
							pt = dmPointer{}
						}
						return a.liveCellFly(cell, w, h, late, pt)
					})
				})
			}

			// 左上角直播状态。
			badge := ui.Row(c.Key("live-badge")).Absolute().Top(8).Left(10).Gap(6).AlignItems(ui.Center).PassThrough()
			if cell.state != livepkg.StateOffline && !cell.paused {
				badge.Opacity(alpha)
			}
			badge.Children(func() {
				switch {
				case cell.state == livepkg.StateOffline:
					ui.Row(c).Height(20).PaddingX(7).Radius(4).AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.68)).Children(func() {
						ui.Text(c, tl("未开播")).FontSize(10.5).FontWeight(600).TextColor(ui.RGBA(255, 255, 255, 0.8)).SingleLine()
					})
				case cell.paused:
					ui.Row(c).Height(20).PaddingX(7).Radius(4).AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.68)).Children(func() {
						txt := onOff(cell.pauseSuspended, "已暂停 · 省流待机", "已暂停")
						ui.Text(c, tl(txt)).FontSize(10.5).FontWeight(600).TextColor(white).SingleLine()
					})
				default:
					liveTxt := "LIVE"
					if cell.platform != livepkg.PlatformBili && cell.fallbackStage == 1 {
						liveTxt = "LIVE · H.264"
					} else if cell.activeProto != "" {
						liveTxt = "LIVE · " + cell.activeProto
					}
					ui.Row(c).Height(20).PaddingX(7).Gap(4).Radius(4).AlignItems(ui.Center).Background(livePlatformColor(cell.platform)).Children(func() {
						ui.Box(c).Size(5, 5).Radius(2.5).Background(white)
						rawText(c, liveTxt).FontSize(9.5).FontWeight(800).TextColor(white).SingleLine()
					})
				}
				if cell.category != "" {
					ui.Row(c).Height(20).PaddingX(7).Radius(4).AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.55)).Children(func() {
						rawText(c, cell.category).FontSize(10.5).TextColor(ui.RGBA(255, 255, 255, 0.9)).SingleLine()
					})
				}
			})

			switch {
			case cell.loading || waitingPicture:
				msg := onOff(cell.loading, "正在连接直播流…", "正在缓冲直播画面…")
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(8).PassThrough().Children(func() {
					ui.Spinner(c).Size(24, 24).TextColor(white).Label(tl("正在连接直播流"))
					ui.Text(c, tl(msg)).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.86))
				})
			case cell.state == livepkg.StateOffline:
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(8).Padding(16).Children(func() {
					ui.Text(c, tl("主播当前未开播")).FontSize(14).FontWeight(600).TextColor(white)
					if ui.Button(c.Key("live-check-again"), tl("重新检测")).Clicked() {
						a.liveReloadForCell(cell)
					}
				})
			case cell.errMsg != "":
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(8).Padding(16).Children(func() {
					ui.Text(c, tl("直播流连接失败")).FontSize(13.5).FontWeight(600).TextColor(white)
					rawText(c, cell.errMsg).FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.78)).TextAlign(ui.Center).MaxLines(3)
					ui.Row(c).Gap(8).Children(func() {
						if ui.Button(c.Key("live-retry"), tl("重试连接")).Clicked() {
							a.liveReloadForCell(cell)
						}
						if !a.livePlatformLoggedIn(l, cell.platform) {
							if ui.Button(c.Key("live-err-login"), tl("账号登录")).Clicked() {
								a.liveCellLogin(cell)
							}
						}
					})
				})
			}
		})

		// 触屏播放器外壳：MyLive 唯一的播放器界面。
		if a.shellStage(c, a.liveShell(l, cell), bounds.W, bounds.H, alpha, wantControls) {
			cell.hud.overlayHovered = true
		}
		a.boostBadge(c)
		a.stageIndicator(c)
	})
}

func (a *app) liveCellLogin(cell *liveCell) {
	if cell != nil {
		a.liveOpenAuthDialog(cell.platform)
	}
}

// livePickQualityForCell plays a cell at quality q; one locked behind signing in
// opens that platform's 扫码 instead.
func (a *app) livePickQualityForCell(cell *liveCell, q livepkg.Quality) {
	cell.menuOpen = ""
	if q.Locked {
		a.liveCellLogin(cell)
		return
	}
	cell.qualityID = q.ID
	a.liveLoadStreamForCell(cell, false)
}

func (a *app) liveCellChat(c *ui.Context, l *liveApp, cell *liveCell, closeChat func()) {
	svc := l.service()
	canSend := cell.hasRoom() && svc != nil && svc.CanSendDanmaku(cell.platform)
	readOnly := "当前未打开直播间"
	var signIn func()
	if cell.hasRoom() {
		if cell.platform == livepkg.PlatformBili {
			readOnly = "登录 B 站账号后可直接发送弹幕"
			if !a.livePlatformLoggedIn(l, livepkg.PlatformBili) {
				signIn = func() { a.liveCellLogin(cell) }
			}
		} else {
			readOnly = "当前平台支持实时接收弹幕"
		}
	}
	title := "直播互动"
	if cell.hasRoom() {
		title = firstNonEmptyStr(cell.anchor, cell.displayTitle())
	}
	drawer := a.liveChatDrawer(c, liveChatDrawerSpec{
		ReadOnlyAction:      signIn,
		ReadOnlyActionLabel: "去登录",
		Key:                 "mylive-chat",
		Width:               304,
		Title:               title,
		Connected:           cell.wsOnline,
		StatusText:          cell.wsStatusTxt,
		OnClose:             closeChat,
		List:                &cell.chatList,
		Items:               cell.messages,
		CanSend:             func() bool { return canSend },
		OnSend:              func() { a.liveSendDanmakuForCell(cell) },
		Draft:               &cell.chatDraft,
		Input:               &cell.chatBox,
		Sending:             cell.chatSending,
		ReadOnlyHint:        readOnly,
	})
	cell.chatBody = drawer.Bounds()
}

func (a *app) liveShell(l *liveApp, cell *liveCell) shellData {
	title := strings.TrimSpace(cell.title)
	anchor := strings.TrimSpace(cell.anchor)
	if anchor == "" {
		anchor = firstNonEmptyStr(title, livePlatformLabel(cell.platform)+"直播")
	}
	date := strings.TrimSpace(cell.category)
	if date == "" {
		date = "直播中"
	}
	d := shellData{
		Author:       anchor,
		NoAt:         true,
		Date:         date,
		Desc:         title,
		Avatar:       cell.coverURL,
		HideAvatar:   cell.coverURL == "" && !livepkg.IsLivePlatform(cell.platform),
		Live:         true,
		LikeReserved: true,
		LiveViewers:  "直播中",
		Paused:       cell.paused,
		DanmakuOn:    l.showsDanmaku(cell),
		HasDanmaku:   true,
		Muted:        a.muted,
		Volume:       a.volume,
		FullScreen:   a.fullScreen(),

		DanmakuSettingsOpen: &l.dmSettingsOpen,
		DanmakuPick:         func() (dmPicked, bool) { return cell.dm.pickedInfo(a, 0) },
		OnDanmakuDismiss:    cell.dm.unpick,
		DrawAvatar: func(c *ui.Context, size float32) {
			if cell.coverURL != "" && l.img != nil {
				if bmp := l.img.getSized(cell.coverURL, avatarEdge); bmp != nil {
					ui.Image(c, bmp).Fill().Fit(ui.Cover)
					return
				}
			}
			ui.Box(c).Size(size, size).Center().Children(func() {
				ui.Image(c, livePlatformLogo(cell.platform)).Size(size*0.7, size*0.7).Fit(ui.Contain)
			})
		},
		OnToggle: func() { a.liveTogglePlayForCell(cell) },
		OnReload: func() { a.liveReloadForCell(cell) },
		OnComment: func() {
			l.chatOpen = !l.chatOpen
			a.shell.comments = l.chatOpen
		},
		OnShare: func() { a.biliCopy(livepkg.CanonicalURL(cell.platform, cell.roomID), "已复制直播间链接") },
		OnCopyLink: func() {
			a.biliCopy(livepkg.CanonicalURL(cell.platform, cell.roomID), "已复制直播间链接")
		},
		OnVolume:     func(v float64) { a.setVolume(v, v == 0) },
		OnMute:       func() { a.shellToggleMute() },
		OnFullScreen: func() { a.toggleFullScreen() },
		OnDanmaku: func() {
			a.liveSetAllDanmaku(!l.showsDanmaku(cell))
		},
		OnDanmakuSend: func() { a.liveSendDanmakuForCell(cell) },
		Debug:         func() []shellInfoRow { return a.livePlaybackInfo(l, cell) },
	}
	if !l.chatOpen {
		d.DanmakuText, d.DanmakuBox = &cell.chatDraft, &cell.chatBox
	}
	// 画质与线路统一放进外壳的清晰度菜单：前几项为清晰度，后几项为线路。
	type pick struct {
		quality *livepkg.Quality
		line    *livepkg.Line
	}
	var picks []pick
	for i := range cell.plan.Qualities {
		q := &cell.plan.Qualities[i]
		label := q.Label
		if q.Locked {
			label += " · 扫码解锁"
		}
		on := q.Active || (cell.qualityID != "" && q.ID == cell.qualityID)
		if cell.qualityID == "" && q.Active {
			on = true
		}
		d.Qualities = append(d.Qualities, shellChoice{Label: label, On: on})
		picks = append(picks, pick{quality: q})
	}
	for i := range cell.plan.Lines {
		ln := &cell.plan.Lines[i]
		label := ln.Label
		if label == "" {
			label = fmt.Sprintf("线路 %d", i+1)
		}
		d.Qualities = append(d.Qualities, shellChoice{Label: label, On: cell.lineActive(*ln)})
		picks = append(picks, pick{line: ln})
	}
	d.OnQuality = func(i int) {
		if i < 0 || i >= len(picks) {
			return
		}
		if p := picks[i]; p.quality != nil {
			a.livePickQualityForCell(cell, *p.quality)
		} else if p.line != nil {
			cell.lineID = p.line.ID
			a.liveLoadStreamForCell(cell, true)
		}
	}
	return d
}

func (a *app) livePlaybackInfo(l *liveApp, cell *liveCell) []shellInfoRow {
	if l == nil || cell == nil {
		return nil
	}
	return []shellInfoRow{
		{Label: "平台", Value: livePlatformLabel(cell.platform)},
		{Label: "画质", Value: cell.qualityShown()},
		{Label: "线路", Value: cell.lineShown()},
		{Label: "协议", Value: cell.activeProto},
		{Label: "房间", Value: cell.roomID},
		{Label: "状态", Value: string(cell.state)},
	}
}
