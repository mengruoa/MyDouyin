package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/aisub"
	"douyin/internal/bili"
	"douyin/internal/media"
)

const biliLiveMaxMessages = 300

type biliLiveList struct {
	items   []bili.LiveRoom
	seen    map[int64]bool
	page    int
	hasMore bool
	loaded  bool
	loading bool
	err     string
	gen     int
	list    ui.ListState
}

func newBiliLiveList() *biliLiveList {
	return &biliLiveList{seen: map[int64]bool{}, page: 1, hasMore: true}
}

func (l *biliLiveList) reset() {
	l.gen++
	l.items = nil
	l.seen = map[int64]bool{}
	l.page = 1
	l.hasMore = true
	l.loaded = false
	l.loading = false
	l.err = ""
	l.list = ui.ListState{}
}

func (l *biliLiveList) appendUnique(items []bili.LiveRoom) {
	if l.seen == nil {
		l.seen = map[int64]bool{}
	}
	for _, r := range items {
		if r.RoomID > 0 {
			if l.seen[r.RoomID] {
				continue
			}
			l.seen[r.RoomID] = true
		}
		l.items = append(l.items, r)
	}
}

type biliLivePlayer struct {
	room    bili.LiveRoom
	pb      bili.LivePlayback
	wantQN  int
	pl      players
	loading bool
	cancel  context.CancelFunc
	loadGen int
	errMsg  string
	paused  bool
	// watchedShow is B站's "看过" line (watched_show.text_large), from the H5
	// room info PiliPlus reads and from WATCHED_CHANGE over the live socket.
	watchedShow string

	hud            hgStageHUD
	dmSettingsOpen bool
	drawerOpen     bool
	drawerBody     ui.Rect // the chat panel's area, where a right swipe puts it away
	drawerSwipe    sidebarSwipe

	following  bool
	followBusy bool

	// Real-time WebSocket danmaku & live chat
	startedAt    time.Time
	wsStop       func()
	wsGen        int
	wsOnline     bool
	msgSeq       int64
	messages     []liveChatItem
	bullets      []dmBullet     // live bullets with monotonic Seq, Color, and Mode fed to GPU danmakuLayer
	screenDMs    []bili.Danmaku // retained alongside bullets for legacy callers/tests
	dm           dmField
	chatList     ui.ListState
	chatDraft    string
	chatBox      ui.Handle
	shellChatBox ui.Handle // the touch shell bar's own field, so both may show at once
	chatSending  bool
}

func (lp *biliLivePlayer) releaseStream() {
	if lp == nil {
		return
	}
	if lp.cancel != nil {
		lp.cancel()
		lp.cancel = nil
	}
	lp.loading = false
	lp.loadGen++
	lp.pl.close()
	lp.pl = players{}
}

func (lp *biliLivePlayer) closeAll() {
	if lp == nil {
		return
	}
	lp.releaseStream()
	lp.wsGen++
	if lp.wsStop != nil {
		lp.wsStop()
		lp.wsStop = nil
	}
	lp.wsOnline = false
}

func (lp *biliLivePlayer) applyVolume(gain float64, muted bool) {
	if lp == nil {
		return
	}
	if lp.pl.live != nil {
		lp.pl.live.SetLoudnessNorm(loudnessNormNow.Load())
		lp.pl.live.SetMuted(muted)
		lp.pl.live.SetVolume(gain)
	}
	if cp, ok := lp.pl.vp.(hgClockPlayer); ok {
		cp.SetMuted(muted)
		cp.SetVolume(gain)
	}
}

func (a *app) biliLivePlaying() bool {
	if a.mode != modeBili || a.bili == nil {
		return false
	}
	top := a.bili.top()
	return top != nil && top.kind == biliPageLive
}

// biliReleaseLive tears down the active live room without leaving full screen
// or theater, so opening another video/PGC/live keeps the current window state (#281).
func (a *app) biliReleaseLive() {
	if a.bili != nil && a.bili.live != nil {
		a.bili.live.closeAll()
		a.bili.live = nil
	}
	a.clearDanmakuCanvases()
	a.dropPicture(modeBili)
}

func (a *app) biliStopLive() {
	a.biliReleaseLive()
	if a.theater {
		a.setFullScreen(false)
	}
}

func (b *biliApp) activeLiveList() *biliLiveList {
	if b.root == biliRootLiveFollowing {
		return b.liveFollowing
	}
	return b.liveLobby
}

func (a *app) biliLoadLiveLobby(reset bool) {
	b := a.bili
	if b == nil || b.svc == nil {
		return
	}
	load := b.svc.LiveRecommend
	if b.root == biliRootLiveFollowing {
		if !b.signedIn {
			return
		}
		load = b.svc.LiveFollowing
	}
	l := b.activeLiveList()
	if reset {
		l.reset()
	}
	if l.loading || (!reset && l.loaded && !l.hasMore) {
		return
	}
	l.loading = true
	l.err = ""
	gen, reqPage := l.gen, max(1, l.page)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), biliRequestTimeout)
		items, hasMore, err := load(ctx, reqPage)
		cancel()
		a.post(func() {
			if a.bili != b || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = err.Error()
				return
			}
			l.loaded = true
			l.err = ""
			l.appendUnique(items)
			l.page = reqPage + 1
			l.hasMore = hasMore
		})
	}()
}

// biliOpenLive enters a Bilibili live room, resolves its HLS-TS stream, and
// connects the real-time WebSocket danmaku feed.
func (a *app) biliOpenLive(room bili.LiveRoom) {
	if room.RoomID <= 0 {
		return
	}
	b := a.ensureBili()
	a.biliReleasePlayer()
	a.biliReleaseLive()

	lp := &biliLivePlayer{
		room:      room,
		startedAt: time.Now(),
	}
	p := &biliPage{
		kind:  biliPageLive,
		title: biliFirstNonEmpty(room.Title, fmt.Sprintf("直播间 %d", room.RoomID)),
		live:  room,
	}
	if top := b.top(); top != nil && top.kind == biliPageLive {
		b.stack[len(b.stack)-1] = p
	} else {
		b.stack = append(b.stack, p)
	}
	b.live = lp
	a.shell.comments = false

	a.biliLoadLiveInfo(lp, p)
	a.biliLoadLiveStream(lp)
	a.biliConnectLiveWS(lp)
}

func (a *app) biliLoadLiveInfo(lp *biliLivePlayer, p *biliPage) {
	b := a.bili
	if b == nil || b.svc == nil || lp == nil {
		return
	}
	roomID, svc := lp.room.RoomID, b.svc
	signedIn := b.signedIn
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), biliRequestTimeout)
		info, err := svc.LiveRoomInfo(ctx, roomID)
		var (
			following bool
			prof      bili.SpaceProfile
			hasProf   bool
		)
		uid := lp.room.UID
		if err == nil && info.UID > 0 {
			uid = info.UID
		}
		if uid > 0 && lp.room.UName == "" {
			if sp, perr := svc.SpaceProfile(ctx, uid); perr == nil && sp.Name != "" {
				prof = sp
				hasProf = true
			}
		}
		if signedIn && uid > 0 {
			following, _ = svc.AuthorRelation(ctx, uid)
		}
		watched := ""
		if wp, ok := svc.(interface {
			LiveWatchedShow(context.Context, int64) (string, error)
		}); ok {
			watched, _ = wp.LiveWatchedShow(ctx, roomID)
		}
		cancel()
		a.post(func() {
			if a.bili != b || b.live != lp {
				return
			}
			if err == nil {
				if info.Title != "" {
					lp.room.Title = info.Title
					if p != nil {
						p.title = info.Title
					}
				}
				if info.UID > 0 {
					lp.room.UID = info.UID
				}
				if info.Cover != "" {
					lp.room.Cover = info.Cover
				}
				if info.AreaName != "" {
					lp.room.AreaName = info.AreaName
				}
				if info.Online > 0 {
					lp.room.Online = info.Online
				}
				lp.room.LiveStatus = info.LiveStatus
			}
			if hasProf {
				lp.room.UName = prof.Name
				if lp.room.Face == "" {
					lp.room.Face = prof.Avatar
				}
			}
			if watched != "" {
				lp.watchedShow = watched
			}
			lp.following = following
		})
	}()
}

func (a *app) openBiliLiveDefault(ctx context.Context, rawURL string, opts media.StreamOptions, native bool) (players, error) {
	var pl players
	var err error
	opts.LoudnessNorm = loudnessNormNow.Load()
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
	if err == nil {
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

func (a *app) biliLoadLiveStream(lp *biliLivePlayer) {
	a.biliOpenLiveLine(lp, 0)
}

func (a *app) biliOpenLiveLine(lp *biliLivePlayer, first int) {
	b := a.bili
	if b == nil || b.svc == nil || lp == nil || lp.room.RoomID <= 0 {
		return
	}
	lp.releaseStream()
	ctx, cancel := context.WithCancel(context.Background())
	lp.cancel = cancel
	lp.loading = true
	lp.errMsg = ""
	gen, roomID, qn, svc := lp.loadGen, lp.room.RoomID, lp.wantQN, b.svc
	pauseOnOpen := a.pauseOnOpen()
	native := a.win != nil && media.NativeAvailable
	openFn := a.openBiliStream
	if openFn == nil {
		openFn = a.openBiliLiveDefault
	}

	pb := lp.pb
	go func() {
		var err error
		if first == 0 {
			rctx, rcancel := context.WithTimeout(ctx, biliRequestTimeout)
			pb, err = svc.LivePlayURL(rctx, roomID, qn)
			rcancel()
		}
		var pl players
		if err == nil && first >= len(pb.URLs) {
			err = errors.New("未获取到直播流地址")
		}
		if err == nil {
			opts := media.StreamOptions{
				Headers: pb.MediaHeaders,
				Client:  svc.MediaClient(),
			}
			var lastErr error
			for i := first; i < len(pb.URLs); i++ {
				u := pb.URLs[i]
				if ctx.Err() != nil {
					lastErr = ctx.Err()
					break
				}
				attemptCtx := ctx
				var attemptCancel context.CancelFunc
				if i < len(pb.URLs)-1 {
					attemptCtx, attemptCancel = context.WithTimeout(ctx, 12*time.Second)
				}
				p, perr := openFn(attemptCtx, u, opts, native)
				if attemptCancel != nil {
					attemptCancel()
				}
				if perr == nil {
					pl = p
					pl.stream = i // the address 外部播放 hands over
					lastErr = nil
					break
				}
				lastErr = perr
			}
			err = lastErr
		}

		a.post(func() {
			if a.bili != b || b.live != lp || lp.loadGen != gen || ctx.Err() != nil {
				pl.close()
				cancel()
				return
			}
			lp.loading = false
			lp.cancel = nil
			cancel()
			if pb.Quality > 0 || len(pb.AcceptQualities) > 0 {
				lp.pb = pb
			}
			if err != nil {
				pl.close()
				lp.errMsg = err.Error()
				return
			}
			lp.pb = pb
			lp.pl = pl
			lp.errMsg = ""
			if first == 0 {
				lp.paused = pauseOnOpen()
			}
			if lp.paused {
				lp.pl.pause()
				return
			}
			volumeNow.Store(a.loudness())
			lp.pl.vp.Play()
			lp.applyVolume(a.sound(modeBili))
			if lp.pl.live != nil {
				lp.pl.live.Play()
			}
		})
	}()
}

func (a *app) biliConnectLiveWS(lp *biliLivePlayer) {
	b := a.bili
	if b == nil || b.svc == nil || lp == nil || lp.room.RoomID <= 0 {
		return
	}
	if lp.wsStop != nil {
		lp.wsStop()
		lp.wsStop = nil
	}
	lp.wsGen++
	gen, roomID, svc := lp.wsGen, lp.room.RoomID, b.svc

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		stopFn, err := svc.LiveConnect(ctx, roomID, func(ev bili.LiveEvent) {
			a.post(func() {
				if a.bili != b || b.live != lp || lp.wsGen != gen {
					return
				}
				a.biliHandleLiveEvent(lp, ev)
			})
		})
		cancel()
		a.post(func() {
			if a.bili != b || b.live != lp || lp.wsGen != gen {
				if stopFn != nil {
					stopFn()
				}
				return
			}
			if err != nil {
				return
			}
			lp.wsStop = stopFn
			lp.wsOnline = true
		})
	}()
}

func biliLiveBullet(d bili.Danmaku) dmBullet {
	mode := uint8(1)
	if d.Mode > 0 && d.Mode <= math.MaxUint8 {
		mode = uint8(d.Mode)
	}
	var seq uint64
	if d.ID > 0 {
		seq = uint64(d.ID)
	}
	return dmBullet{
		At:    d.At,
		Text:  d.Text,
		Color: d.Color,
		Mode:  mode,
		Seq:   seq,
	}
}

func (a *app) biliLiveApply(lp *biliLivePlayer, d bili.Danmaku) {
	if lp == nil || d.Text == "" {
		return
	}
	if d.ID <= 0 {
		lp.msgSeq++
		d.ID = lp.msgSeq
	}
	if d.Mode <= 0 {
		d.Mode = 1
	}
	b := biliLiveBullet(d)
	lp.bullets = append(lp.bullets, b)
	lp.screenDMs = append(lp.screenDMs, d)
	if drop := len(lp.bullets) - biliLiveMaxMessages; drop > 0 {
		for _, old := range lp.bullets[:drop] {
			lp.dm.drop(old)
		}
		lp.bullets = slices.Delete(lp.bullets, 0, drop)
		if dropSD := len(lp.screenDMs) - biliLiveMaxMessages; dropSD > 0 {
			lp.screenDMs = slices.Delete(lp.screenDMs, 0, dropSD)
		}
		flightDur := lp.dm.flight
		if flightDur <= 0 {
			flightDur = a.dmVideoFlight()
		}
		lp.dm.prune(d.At, flightDur)
	}
}

func (a *app) biliHandleLiveEvent(lp *biliLivePlayer, ev bili.LiveEvent) {
	if lp == nil {
		return
	}
	if ev.Kind == bili.LiveEventPopularity {
		if int64(ev.Popularity) > 0 {
			lp.room.Online = int64(ev.Popularity)
		}
		return
	}
	if ev.Kind == bili.LiveEventWatched {
		if text := strings.TrimSpace(ev.Text); text != "" {
			lp.watchedShow = text
		}
		return
	}
	lp.msgSeq++
	at := time.Since(lp.startedAt)
	chatKind := liveChatMessage
	switch ev.Kind {
	case bili.LiveEventSuperChat:
		chatKind = liveChatSuperChat
	case bili.LiveEventGift:
		chatKind = liveChatGift
	case bili.LiveEventStatus, bili.LiveEventInteract:
		chatKind = liveChatNotice
	}
	lp.messages = append(lp.messages, liveChatItem{
		Key:      lp.msgSeq,
		Kind:     chatKind,
		User:     ev.User,
		Text:     ev.Text,
		Color:    ev.Color,
		GiftName: ev.GiftName,
		GiftNum:  ev.GiftNum,
		Price:    ev.PriceCNY,
	})
	if len(lp.messages) > biliLiveMaxMessages {
		lp.messages = lp.messages[len(lp.messages)-biliLiveMaxMessages:]
	}
	if ev.Kind == bili.LiveEventDanmaku && ev.Text != "" {
		a.biliLiveApply(lp, bili.Danmaku{
			ID:    lp.msgSeq,
			At:    at,
			Mode:  1,
			Color: ev.Color,
			Text:  ev.Text,
		})
	}
}

func (a *app) biliSendLiveChat(lp *biliLivePlayer) {
	if !a.biliRequireLogin("登录后可发送直播弹幕") || lp == nil || lp.chatSending {
		return
	}
	text := strings.TrimSpace(lp.chatDraft)
	if text == "" {
		return
	}
	b := a.bili
	lp.chatSending = true
	roomID, svc := lp.room.RoomID, b.svc

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), biliRequestTimeout)
		err := svc.SendLiveDanmaku(ctx, roomID, text)
		cancel()
		a.post(func() {
			if a.bili != b || b.live != lp {
				return
			}
			lp.chatSending = false
			if err != nil {
				a.toast = err.Error()
				return
			}
			lp.chatDraft = ""
			a.biliHandleLiveEvent(lp, bili.LiveEvent{
				Kind:  bili.LiveEventDanmaku,
				User:  biliFirstNonEmpty(b.account.Name, "我"),
				Text:  text,
				Color: 0xFFFFFF,
			})
		})
	}()
}

func (a *app) biliToggleLivePlay() {
	if a.bili == nil || a.bili.live == nil {
		return
	}
	lp := a.bili.live
	if lp.pl.vp == nil {
		return
	}
	a.blurClick.cancelArmed()
	lp.paused = !lp.paused
	if lp.paused {
		lp.pl.vp.Pause()
		if lp.pl.live != nil {
			lp.pl.live.Pause()
		}
	} else {
		volumeNow.Store(a.loudness())
		lp.pl.vp.Play()
		lp.applyVolume(a.sound(modeBili))
		if lp.pl.live != nil {
			lp.pl.live.Play()
		}
	}
}

// biliLiveSetQuality plays the room in opt's definition.
func (a *app) biliLiveSetQuality(lp *biliLivePlayer, opt bili.LiveQuality) {
	lp.wantQN = opt.QN
	a.toast = "直播清晰度：" + opt.Label
	a.biliLoadLiveStream(lp)
}

// biliLiveFly is the bullet comments flying over the room's picture, w×h,
// for a frame late as danmakuLayer gives it.
func (a *app) biliLiveFly(lp *biliLivePlayer, w, h float32, late time.Duration, pt dmPointer) ([]dmFlying, time.Duration) {
	if a.dmOff {
		return nil, 0
	}
	t := time.Since(lp.startedAt) - late
	if len(lp.bullets) == 0 && len(lp.screenDMs) > 0 {
		return flyDanmakuBulletsBy(a, &lp.dm, lp.screenDMs, biliLiveBullet, t, w, h, a.dmVideoFlight(), pt)
	}
	return flyDanmakuBullets(a, &lp.dm, lp.bullets, t, w, h, pt)
}

// --- Live Lobby View ---

func (a *app) biliLiveLobbyView(c *ui.Context, b *biliApp) {
	title, subtitle, action := "bilibili 直播", "原生 HLS 直播流与实时弹幕互动", "换一换"
	key, empty := "live-lobby", "暂无正在直播的房间"
	if b.root == biliRootLiveFollowing {
		title, subtitle, action = "关注直播", "只显示你关注且正在直播的 UP 主", "刷新"
		key, empty = "live-following", "关注的 UP 主暂未开播"
		if !b.signedIn {
			a.biliLoginRequiredCard(c, key, "登录查看关注直播", subtitle)
			return
		}
	}
	l := b.activeLiveList()
	winW, _ := a.roomSize(c)
	inset := biliFeedMargin(winW - a.pageLeft())
	ui.Row(c.Key("bili-live-bar")).Height(48).Padding(4, inset+barGutter, 4, inset).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl(title)).FontSize(17).FontWeight(700).TextColor(pal.strong)
		ui.Text(c, tl(subtitle)).FontSize(12.5).TextColor(pal.faint).Grow(1).SingleLine()
		rb := ui.ButtonBase(c.Key("bili-live-refresh")).Height(30).PaddingX(12).Gap(5).Radius(6).
			AlignItems(ui.Center).FocusRing(false).Label(tl(action))
		rb.Background(onOff(rb.Hovered(), pal.pillHoverBg, pal.pillBg)).Border(1, pal.pillBorder)
		rb.Children(func() {
			spinningRefresh(c, rb, iconRefresh, 13).TextColor(onOff(rb.Hovered(), pal.accent, pal.text))
			ui.Text(c, tl(action)).FontSize(12.5).FontWeight(500).TextColor(onOff(rb.Hovered(), pal.accent, pal.text)).SingleLine()
		})
		if rb.Clicked() {
			a.biliLoadLiveLobby(true)
		}
	})
	a.biliLiveRoomGrid(c, b, key, l, empty, func() {
		a.biliLoadLiveLobby(false)
	}, func() {
		a.biliLoadLiveLobby(len(l.items) == 0)
	})
}

func (a *app) biliLiveRoomGrid(c *ui.Context, b *biliApp, key string, l *biliLiveList, emptyText string, onMore, onRetry func()) {
	if l == nil {
		return
	}
	w, _ := a.roomSize(c)
	inset := biliFeedMargin(w - a.pageLeft())
	inner := max(480, w-a.pageLeft()-inset*2-barGutter)
	cols := max(3, min(5, int((inner+18)/(248+18))))
	nRows := 0
	if len(l.items) > 0 {
		nRows = (len(l.items) + cols - 1) / cols
	}
	totalRows := nRows + 1
	l.list.KeepOffset = true
	l.list.Key = func(row int) any {
		if row == nRows {
			return "live-foot"
		}
		return row
	}

	a.registerBackToTopList(&l.list)
	ui.List(c.Key("bili-live-grid:"+key), &l.list, totalRows, func(row int) {
		if row >= nRows-2 && l.hasMore && !l.loading && l.err == "" && onMore != nil {
			onMore()
		}
		if row == nRows {
			ui.Column(c.Key("blive-foot")).Padding(16, inset, 32, inset).AlignItems(ui.Center).Children(func() {
				if l.err != "" {
					a.biliErrorBanner(c, key, l.err, onRetry)
					return
				}
				txt := ""
				switch {
				case l.loading:
					txt = "载入直播间中…"
				case l.loaded && len(l.items) == 0:
					txt = emptyText
				case l.loaded && !l.hasMore:
					txt = "没有更多直播间了"
				}
				if txt != "" {
					ui.Text(c, tl(txt)).FontSize(12.5).TextColor(pal.faint)
				}
			})
			return
		}
		start := row * cols
		ui.Row(c).Padding(0, barGutter+inset, 22, inset).Gap(18).AlignItems(ui.Start).Children(func() {
			for j := range cols {
				idx := start + j
				if idx < len(l.items) {
					a.biliLiveCard(c.Key(fmt.Sprintf("blc:%d:%d", idx, l.items[idx].RoomID)), b, l.items[idx]).Grow(1).Basis(0).MinWidth(0)
				} else {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0)
				}
			}
		})
	}).Grow(1).Padding(6, 0, 0, 0)
}

func (a *app) biliLiveCard(c *ui.Context, b *biliApp, r bili.LiveRoom) ui.Element {
	return ui.Column(c).AlignItems(ui.Stretch).Gap(6).Children(func() {
		mainBtn := ui.ButtonBase(c.Key("blive-main")).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(tl(r.Title))
		mainBtn.Children(func() {
			cover := ui.Box(c).AspectRatio(16.0/9.0).Radius(6).Clip().Background(pal.well).
				Border(1, onOff(mainBtn.Hovered(), pal.cardHoverBd, pal.cardBorder))
			cover.Children(func() {
				if bmp := b.img.getSized(bili.ResizeImageURL(r.Cover, 640, 360), coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFade)
				}
				// Top-left LIVE pill
				ui.Row(c).Absolute().Top(6).Left(6).Padding(2, 6).Gap(4).Radius(4).AlignItems(ui.Center).Background(pal.accent).Children(func() {
					ui.Box(c).Size(5, 5).Radius(3).Background(white)
					ui.Text(c, "LIVE").FontSize(9.5).FontWeight(800).TextColor(white).SingleLine()
				})
				ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Padding(22, 8, 6, 8).Gap(8).AlignItems(ui.Center).
					Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.72), 180).Children(func() {
					if r.AreaName != "" {
						ui.Text(c, tl(r.AreaName)).FontSize(11).FontWeight(500).TextColor(white).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					} else {
						ui.Spacer(c)
					}
					if r.Online > 0 {
						ui.Text(c, tl("人气 "+biliCount(r.Online))).FontSize(11).FontWeight(600).TextColor(white).SingleLine()
					}
				})
			})
			ui.Box(c).Height(38).Children(func() {
				ui.Text(c, tl(r.Title)).FontSize(14).FontWeight(500).
					TextColor(onOff(mainBtn.Hovered(), pal.accent, pal.strong)).MaxLines(2)
			})
		})
		if mainBtn.Clicked() {
			a.biliOpenLive(r)
		}

		upBtn := ui.ButtonBase(c.Key("blive-up")).Row().Gap(6).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(tl(r.UName))
		upBtn.Children(func() {
			a.biliAvatar(c, b, r.Face, r.UName, 18)
			ui.Text(c, tl(r.UName)).FontSize(12).TextColor(onOff(upBtn.Hovered(), pal.accent, pal.faint)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		})
		if upBtn.Clicked() {
			if r.UID > 0 {
				a.biliOpenSpace(r.UID, r.UName, r.Face)
			} else {
				a.biliOpenLive(r)
			}
		}
	})
}

// --- Authentic live.bilibili.com Two-Column Live Room ---

func (a *app) biliLivePlayerView(c *ui.Context, b *biliApp, p *biliPage) {
	lp := b.live
	if lp == nil {
		lp = &biliLivePlayer{room: p.live, startedAt: time.Now()}
		b.live = lp
	}
	lp.drawerBody = ui.Rect{}
	ui.Row(c.Key("bili-live-shell-row")).Grow(1).AlignItems(ui.Stretch).Children(func() {
		a.biliLiveStage(c, b, lp, false)
		switch {
		case a.shell.comments && lp.drawerOpen:
			a.biliLiveDrawer(c, b, lp, true)
		case !lp.drawerOpen:
			a.shell.comments = false
		}
	})
}

func (a *app) biliLiveStage(c *ui.Context, b *biliApp, lp *biliLivePlayer, attachHeader bool) {
	// Media Foundation can reject a live stream after open has succeeded.
	if lp.pl.vp != nil && lp.pl.stream+1 < len(lp.pb.URLs) {
		if err := lp.pl.vp.Err(); err != nil && !errors.Is(err, io.EOF) {
			a.biliOpenLiveLine(lp, lp.pl.stream+1)
		}
	}
	radius := float32(8)
	if a.theater {
		radius = 0
	}
	box := ui.Box(c.Key("bili-live-stage")).Grow(1).MinHeight(240).Clip().Radius(radius).Background(ui.RGB(0, 0, 0))
	box.Transition(sheetWidthMotion)
	if nativePlayer(lp.pl.vp) {
		box.Background(ui.Color{})
	}
	box.Children(func() {
		picture := ui.Box(c.Key("bili-live-pic")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		picture.HandleInput(a.videoInput(a.biliToggleLivePlay))
		a.touchUpdate(c, a.biliLiveTouchPlayer(lp, picture))

		bounds := box.Bounds()
		now := c.Now()
		px, py, over := box.PointerPosition()
		if px != a.shell.lastPx || py != a.shell.lastPy {
			if !a.touch.on {
				a.shell.barHidden = false
			}
			a.shell.lastPx, a.shell.lastPy = px, py
		}
		overBar := over && bounds.H > 0 && py >= bounds.H-64
		pinned := lp.paused || lp.errMsg != "" || lp.loading || overBar ||
			a.shell.anyPanel() || a.shell.sliderDragging || !a.clear && a.shell.descOpen ||
			c.Focused(lp.chatBox) || c.Focused(lp.shellChatBox) || lp.chatSending
		engaged := a.shell.anyPanel() || a.shell.sliderDragging || !a.clear && a.shell.descOpen
		wantControls, hideIn := lp.hud.want(now, px, py, over, pinned, engaged)
		if a.shell.barHidden {
			wantControls, hideIn = false, 0
		}
		a.clearStage = true
		lp.hud.visible = wantControls
		if hideIn > 0 {
			c.After(hideIn)
		}
		alpha := box.AnimateTo("bili-live-ctrl-alpha", onOff(wantControls, float32(1), float32(0)), ui.Animation{Duration: 200 * time.Millisecond})
		if !wantControls {
			box.Cursor(ui.CursorNone)
			picture.Cursor(ui.CursorNone)
		}

		picture.Children(func() {
			if lp.pl.vp != nil {
				a.mainVideo.video(c, lp.pl.vp, false, ui.Element{}, radius).Fill().Fit(ui.Contain)
			}
			if !videoPictureReady(lp.pl.vp) && b != nil && b.img != nil && lp.room.Cover != "" {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGB(0, 0, 0)).PassThrough().Children(func() {
					if bmp := b.img.get(bili.ResizeImageURL(lp.room.Cover, 960, 540)); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Contain).PassThrough()
					}
				})
			}
		})

		if !a.clear {
			a.danmakuLayer(c, "bili-live-dm-layer", !lp.paused, func(w, h float32, late time.Duration, pt dmPointer) ([]dmFlying, time.Duration) {
				if overBar || lp.hud.overlayHovered {
					pt = dmPointer{}
				}
				return a.biliLiveFly(lp, w, h, late, pt)
			})
		}
		if lp.pl.vp != nil && !lp.paused {
			c.After(500 * time.Millisecond)
		}

		errMsg := lp.errMsg
		if errMsg == "" && lp.pl.vp != nil && lp.pl.vp.Err() != nil && !errors.Is(lp.pl.vp.Err(), io.EOF) {
			errMsg = lp.pl.vp.Err().Error()
		}
		if errMsg != "" {
			ui.Column(c.Key("bili-live-err")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Padding(24).Children(func() {
				a.biliErrorBanner(c, "live-player", errMsg, func() { a.biliLoadLiveStream(lp) })
			})
		} else if lp.loading {
			ui.Column(c.Key("bili-live-loading")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
				ui.Row(c).Padding(10, 16).Radius(10).Background(ui.RGBA(0, 0, 0, 0.62)).PassThrough().Children(func() {
					ui.Text(c, tl("正在连接 B 站直播流…")).FontSize(13).TextColor(white).PassThrough()
				})
			})
		}

		if a.theater && !a.fullScreen() {
			ui.Box(c.Key("bili-live-theater-drag")).Absolute().Top(0).Left(0).Right(0).Height(theaterDragH).DragWindow()
		}
		a.stageIndicator(c)
		subBottom := onOff(wantControls, float32(64), 24)
		subAt := time.Since(lp.startedAt)
		if lp.pl.live != nil {
			subAt = lp.pl.live.Position()
		}
		a.syncAndDrawAISubtitle(c, "blive", lp.aiSubSource(), subAt, lp.paused, false, subBottom, bounds.H)
		// 触屏播放器外壳是 B 站直播唯一的播放器界面。
		if a.shellStage(c, a.biliLiveShell(lp), bounds.W, bounds.H, alpha, wantControls) {
			lp.hud.overlayHovered = true
		}
	})
}

func (a *app) biliLiveFollowButton(c *ui.Context, b *biliApp, lp *biliLivePlayer) {
	if lp.room.UID <= 0 {
		return
	}
	lbl := onOff(lp.following, "已关注", "+ 关注")
	fb := ui.ButtonBase(c.Key("blive-follow")).Height(30).PaddingX(14).Radius(6).Center().FocusRing(false).Disabled(lp.followBusy).Label(tl(lbl))
	if lp.following {
		fb.Background(onOff(fb.Hovered(), pal.pillHoverBg, pal.pillBg)).Border(1, pal.hairline)
	} else {
		fb.Background(onOff(fb.Hovered(), pal.accent.Alpha(0.88), pal.accent))
	}
	fb.Children(func() {
		ui.Text(c, tl(lbl)).FontSize(12.5).FontWeight(600).TextColor(onOff(lp.following, pal.muted, white)).SingleLine()
	})
	if fb.Clicked() {
		a.biliToggleLiveFollow(lp)
	}
}

func (a *app) biliToggleLiveFollow(lp *biliLivePlayer) {
	b := a.bili
	if !a.biliRequireLogin("请先扫码登录 B 站账号") || b == nil || b.svc == nil || lp == nil || lp.followBusy || lp.room.UID <= 0 {
		return
	}
	target := !lp.following
	lp.followBusy = true
	uid, svc := lp.room.UID, b.svc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), biliRequestTimeout)
		err := svc.FollowAuthor(ctx, uid, target)
		cancel()
		a.post(func() {
			if a.bili != b || b.live != lp {
				return
			}
			lp.followBusy = false
			if err != nil {
				a.toast = err.Error()
				return
			}
			lp.following = target
			if target {
				a.toast = "已关注 " + lp.room.UName
			} else {
				a.toast = "已取消关注"
			}
		})
	}()
}

func (lp *biliLivePlayer) aiSubKey() string {
	if lp == nil || lp.room.RoomID == 0 {
		return ""
	}
	return fmt.Sprintf("blive:%d", lp.room.RoomID)
}

func (lp *biliLivePlayer) aiSubSource() aisub.StreamSource {
	if lp == nil || lp.room.RoomID == 0 {
		return aisub.StreamSource{}
	}
	rawURL := ""
	if len(lp.pb.URLs) > 0 {
		rawURL = lp.pb.URLs[0]
	}
	return aisub.StreamSource{
		Key:     lp.aiSubKey(),
		URL:     rawURL,
		Headers: lp.pb.MediaHeaders,
		Live:    true,
		Media:   lp.pl.live,
	}
}

func (a *app) biliLiveDrawer(c *ui.Context, b *biliApp, lp *biliLivePlayer, showAnchor bool) {
	var customHeader func()
	if showAnchor {
		customHeader = func() {
			ui.Row(c.Key("bili-live-head")).Padding(12, 14).Gap(10).AlignItems(ui.Center).Children(func() {
				upBtn := ui.ButtonBase(c.Key("blive-open-space")).Row().Grow(1).Shrink(1).MinWidth(0).Gap(10).
					AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(tl(biliFirstNonEmpty(lp.room.UName, "主播")))
				upBtn.Children(func() {
					a.biliAvatar(c, b, lp.room.Face, lp.room.UName, 34)
					ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						ui.Text(c, tl(biliFirstNonEmpty(lp.room.UName, fmt.Sprintf("房间 %d", lp.room.RoomID)))).FontSize(13.5).FontWeight(700).TextColor(pal.strong).SingleLine()
						meta := fmt.Sprintf("人气 %s", biliCount(lp.room.Online))
						if lp.wsOnline {
							meta += " · 弹幕已连接"
						}
						ui.Text(c, tl(meta)).FontSize(11).TextColor(pal.faint).SingleLine()
					})
				})
				if upBtn.Clicked() && lp.room.UID > 0 {
					a.biliOpenSpace(lp.room.UID, lp.room.UName, lp.room.Face)
				}
				a.biliLiveFollowButton(c, b, lp)
			})
		}
	}
	drawer := a.liveChatDrawer(c, liveChatDrawerSpec{
		Key:       "bili-live-drawer",
		Width:     332,
		Header:    customHeader,
		Connected: lp.wsOnline,
		OnClose:   func() { lp.drawerOpen = false },
		List:      &lp.chatList,
		Items:     lp.messages,
		CanSend:   func() bool { return lp != nil },
		OnSend:    func() { a.biliSendLiveChat(lp) },
		Draft:     &lp.chatDraft,
		Input:     &lp.chatBox,
		Sending:   lp.chatSending,
	})
	motion := videoSheetMotion
	if a.commentsBelow && !a.biliLiveShellFits(lp) {
		motion = commentsBelowMotion
	}
	drawer.Transition(motion)
	lp.drawerBody = drawer.Bounds()
}
