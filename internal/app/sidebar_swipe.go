package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Swiping sideways inside a right-hand sidebar's tab page moves to the tab
// beside the one showing, and carries on: a left swipe opens the next tab,
// a right swipe the previous one. Swiping right from the first tab, 评论,
// puts the sidebar away, as a phone's pages do at their first.
const (
	sidebarSwipeThreshold = 60  // DIPs a finger travels sideways
	sidebarSwipeSlant     = 1.1 // it moves at least this much sideways for every DIP up or down
)

// sidebarSlideDuration is how long a tab page takes to slide across the panel.
const sidebarSlideDuration = 220 * time.Millisecond

// sidebarSwipe follows one press or finger that began inside a sidebar's tab
// page. A press is known by its down and up; a finger also by its touches,
// whose moves the window reports each frame.
type sidebarSwipe struct {
	down        bool
	startX      float32
	startY      float32
	touchID     uint64
	touchX      float32
	touchY      float32
	pendingStep int // a pointer drag's step, taken at the end of the frame unless it selected text
}

func (s *sidebarSwipe) reset() {
	s.down = false
	s.touchID = 0
	s.pendingStep = 0
}

// pointerDown starts the gesture when ev presses inside area. area is in the
// window's coordinates, as ev's X and Y are at the root observing it.
func (s *sidebarSwipe) pointerDown(ev ui.InputEvent, area ui.Rect) {
	if ev.Button != 0 || area.W <= 0 || area.H <= 0 {
		return
	}
	if ev.X < area.X || ev.X > area.X+area.W || ev.Y < area.Y || ev.Y > area.Y+area.H {
		return
	}
	s.down, s.startX, s.startY = true, ev.X, ev.Y
}

// pointerUp finishes the press with how far it moved, when one began in the
// page. A canceled press is no swipe.
func (s *sidebarSwipe) pointerUp(ev ui.InputEvent) (dx, dy float32, ok bool) {
	if ev.Button != 0 || !s.down {
		return 0, 0, false
	}
	s.down = false
	if ev.Canceled {
		return 0, 0, false
	}
	return ev.X - s.startX, ev.Y - s.startY, true
}

// touches follows the window's fingers this frame: one that landed inside
// area begins a gesture, and its lift ends it with how far the finger went.
func (s *sidebarSwipe) touches(fingers []ui.Touch, area ui.Rect) (dx, dy float32, ok bool) {
	for _, f := range fingers {
		switch f.Phase {
		case ui.TouchBegan:
			if s.touchID != 0 || area.W <= 0 || area.H <= 0 {
				continue
			}
			if f.StartX < area.X || f.StartX > area.X+area.W || f.StartY < area.Y || f.StartY > area.Y+area.H {
				continue
			}
			s.touchID, s.touchX, s.touchY = f.ID, f.StartX, f.StartY
		case ui.TouchMoved, ui.TouchStationary:
			// The lift below carries how far the finger went from where it
			// landed; moving does not move that start.
		case ui.TouchEnded:
			if f.ID != s.touchID {
				continue
			}
			s.touchID = 0
			return f.X - s.touchX, f.Y - s.touchY, true
		case ui.TouchCanceled:
			if f.ID == s.touchID {
				s.touchID = 0
			}
		}
	}
	if len(fingers) == 0 {
		s.touchID = 0
	}
	return 0, 0, false
}

// swipeStep is the tab to move to for a drag of dx by dy: +1 the next tab to
// the right, -1 the previous one to the left, and false for a drag mostly up
// or down or one too short. A finger moving left carries the page left,
// bringing the next tab in from the right.
func swipeStep(dx, dy float32) (int, bool) {
	if math.Abs(float64(dx)) < float64(sidebarSwipeThreshold) || math.Abs(float64(dx)) <= math.Abs(float64(dy))*sidebarSwipeSlant {
		return 0, false
	}
	if dx < 0 {
		return 1, true
	}
	return -1, true
}

// sidebarPageMotion slides a tab page across its clipped panel: the old page
// goes out the way the finger moved and the new one follows it in from the
// other side. Both are opaque and move together, like one strip of pages.
func sidebarPageMotion(dir int) ui.ElementTransition {
	if dir == 0 {
		dir = 1
	}
	return ui.ElementTransition{
		Duration: sidebarSlideDuration,
		Ease:     smoothstep,
		Position: true,
		Enter:    &ui.Motion{XPercent: float32(dir) * 100, Opacity: 1},
		Exit:     &ui.Motion{XPercent: float32(-dir) * 100, Opacity: 1},
	}
}

// sidebarPageExit is where the page leaving goes: out the way the finger
// moved, the opposite side of where the page arriving starts.
func sidebarPageExit(dir int) ui.Motion {
	if dir == 0 {
		dir = 1
	}
	return ui.Motion{XPercent: float32(-dir) * 100, Opacity: 1}
}

// sidebarSwipeBlocked reports that something over the app holds the pointer,
// so a drag in a sidebar behind it is no page swipe.
func (a *app) sidebarSwipeBlocked() bool {
	return a.quitConfirmOpen || a.settingsOpen || a.upd.dialogOpen || a.loginOpen || a.group.open || a.relations.open ||
		a.picViewer.open || a.hgModalOpen() || a.biliModalOpen() || a.ytModalOpen() || a.rrModalOpen() || a.tvModalOpen() ||
		a.fqModalOpen() || a.liveModalOpen() || a.xmModalOpen() || a.pluginModalOpen() || a.hubUI.open || a.dl.open ||
		a.lv.modalOpen() && a.isShortVideo()
}

// sidebarSwipeInput sees the pointer's presses and lifts in the main window
// and gives them to whichever sidebar is on screen.
func (a *app) sidebarSwipeInput(ev ui.InputEvent) {
	// A finger's synthetic pointer events duplicate the raw touches that
	// sidebarSwipeTouches follows. Taking both advanced a finger's one swipe
	// two tabs; the mouse and pen have no raw touches and stay here.
	if ev.Pointer == ui.PointerTouch {
		return
	}
	switch {
	case a.mode == modeBili && a.bili != nil:
		if a.biliLivePlaying() {
			a.biliLiveSwipePointer(a.bili.live, ev)
		} else {
			a.biliSwipePointer(a.bili.player, ev)
		}
	case a.mode == modeHongguo && a.hg != nil && a.hg.player != nil:
		a.hgSwipePointer(a.hg.player, ev)
	case a.isShortVideo() && a.sheet != nil:
		a.sheetSwipePointer(a.sheet, ev)
	case a.isShortVideo() && a.liveChat != nil && !a.liveChat.hidden:
		a.douyinLiveSwipePointer(a.liveChat, ev)
	case a.mode == modeLive && a.ml != nil && a.ml.chatOpen:
		a.liveHubSwipePointer(a.ml, ev)
	}
}

// sidebarSwipeSettle takes a pointer drag's tab step once the frame is built:
// a mouse drag over a comment's text selects it instead, and that is no page
// swipe. root is the window's root, whose selection is known within a frame.
func (a *app) sidebarSwipeSettle(c *ui.Context, root ui.Element) {
	switch {
	case a.mode == modeBili && a.bili != nil:
		if a.biliLivePlaying() {
			a.biliLiveSwipeSettle(c, root, a.bili.live)
		} else {
			a.biliSwipeSettle(c, root, a.bili.player)
		}
	case a.mode == modeHongguo && a.hg != nil && a.hg.player != nil:
		a.hgSwipeSettle(c, root, a.hg.player)
	case a.isShortVideo() && a.sheet != nil:
		a.sheetSwipeSettle(c, root, a.sheet)
	case a.isShortVideo() && a.liveChat != nil && !a.liveChat.hidden:
		a.douyinLiveSwipeSettle(c, root, a.liveChat)
	case a.mode == modeLive && a.ml != nil && a.ml.chatOpen:
		a.liveHubSwipeSettle(c, root, a.ml)
	}
}

func (a *app) biliSwipeSettle(c *ui.Context, root ui.Element, bp *biliPlayer) {
	if bp == nil {
		return
	}
	step := bp.drawerSwipe.pendingStep
	bp.drawerSwipe.pendingStep = 0
	if step == 0 || root.HasTextSelection() || !a.biliSwipeAllowed(bp) {
		return
	}
	a.biliTabStep(bp, step)
	c.AnimationFrame()
}

func (a *app) hgSwipeSettle(c *ui.Context, root ui.Element, hp *hgPlayer) {
	if hp == nil {
		return
	}
	step := hp.drawerSwipe.pendingStep
	hp.drawerSwipe.pendingStep = 0
	if step == 0 || root.HasTextSelection() || !a.hgSwipeAllowed(hp) {
		return
	}
	a.hgDrawerSwipeStep(hp, step)
	c.AnimationFrame()
}

func (a *app) sheetSwipeSettle(c *ui.Context, root ui.Element, sh *sheet) {
	if sh == nil {
		return
	}
	step := sh.swipe.pendingStep
	sh.swipe.pendingStep = 0
	if step == 0 || root.HasTextSelection() || !a.sheetSwipeAllowed(sh) {
		return
	}
	a.sheetSwipeStep(sh, step)
	c.AnimationFrame()
}

// sidebarSwipeTouches gives the main window's fingers to the sidebar on
// screen, for the finger drags whose touches the window saw this frame.
func (a *app) sidebarSwipeTouches(fingers []ui.Touch, textSelected bool) {
	switch {
	case a.mode == modeBili && a.bili != nil:
		if a.biliLivePlaying() {
			a.biliLiveSwipeTouches(a.bili.live, fingers, textSelected)
		} else {
			a.biliSwipeTouches(a.bili.player, fingers, textSelected)
		}
	case a.mode == modeHongguo && a.hg != nil && a.hg.player != nil:
		a.hgSwipeTouches(a.hg.player, fingers, textSelected)
	case a.isShortVideo() && a.sheet != nil:
		a.sheetSwipeTouches(a.sheet, fingers, textSelected)
	case a.isShortVideo() && a.liveChat != nil && !a.liveChat.hidden:
		a.douyinLiveSwipeTouches(a.liveChat, fingers, textSelected)
	case a.mode == modeLive && a.ml != nil && a.ml.chatOpen:
		a.liveHubSwipeTouches(a.ml, fingers, textSelected)
	}
}

func (a *app) biliSwipeAllowed(bp *biliPlayer) bool {
	if bp == nil || !bp.drawerOpen || bp.descDialogOpen || a.sidebarSwipeBlocked() || bp.drawerBody.W <= 0 || bp.drawerBody.H <= 0 {
		return false
	}
	// The main window's player shows only while its page is on top; a child
	// window's own view draws it alone.
	return bp.owner != nil || a.biliPlaying()
}

func (a *app) biliSwipePointer(bp *biliPlayer, ev ui.InputEvent) {
	if bp == nil {
		return
	}
	if !a.biliSwipeAllowed(bp) {
		bp.drawerSwipe.reset()
		return
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		bp.drawerSwipe.pointerDown(ev, bp.drawerBody)
	case ui.InputPointerUp:
		if dx, dy, ok := bp.drawerSwipe.pointerUp(ev); ok {
			if step, ok := swipeStep(dx, dy); ok {
				bp.drawerSwipe.pendingStep = step
			}
		}
	}
}

func (a *app) biliSwipeTouches(bp *biliPlayer, fingers []ui.Touch, textSelected bool) {
	if bp == nil {
		return
	}
	if textSelected {
		// A finger dragging out a selection over text is not a tab swipe.
		bp.drawerSwipe.touchID = 0
		return
	}
	if !a.biliSwipeAllowed(bp) {
		bp.drawerSwipe.touchID = 0
		return
	}
	if dx, dy, ok := bp.drawerSwipe.touches(fingers, bp.drawerBody); ok {
		if step, ok := swipeStep(dx, dy); ok {
			a.biliTabStep(bp, step)
		}
	}
}

func (a *app) hgSwipeAllowed(hp *hgPlayer) bool {
	return hp != nil && hp.drawerOpen && a.hgPlaying() && !a.sidebarSwipeBlocked() && hp.drawerBody.W > 0 && hp.drawerBody.H > 0
}

func (a *app) hgSwipePointer(hp *hgPlayer, ev ui.InputEvent) {
	if hp == nil {
		return
	}
	if !a.hgSwipeAllowed(hp) {
		hp.drawerSwipe.reset()
		return
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		hp.drawerSwipe.pointerDown(ev, hp.drawerBody)
	case ui.InputPointerUp:
		if dx, dy, ok := hp.drawerSwipe.pointerUp(ev); ok {
			if step, ok := swipeStep(dx, dy); ok {
				hp.drawerSwipe.pendingStep = step
			}
		}
	}
}

func (a *app) hgSwipeTouches(hp *hgPlayer, fingers []ui.Touch, textSelected bool) {
	if hp == nil {
		return
	}
	if textSelected {
		hp.drawerSwipe.touchID = 0
		return
	}
	if !a.hgSwipeAllowed(hp) {
		hp.drawerSwipe.touchID = 0
		return
	}
	if dx, dy, ok := hp.drawerSwipe.touches(fingers, hp.drawerBody); ok {
		if step, ok := swipeStep(dx, dy); ok {
			a.hgDrawerSwipeStep(hp, step)
		}
	}
}

func (a *app) sheetSwipeAllowed(sh *sheet) bool {
	return a.isShortVideo() && sh != nil && sh == a.sheet && a.showsPlayer() && !a.sidebarSwipeBlocked() && sh.bodyRect.W > 0 && sh.bodyRect.H > 0
}

func (a *app) sheetSwipePointer(sh *sheet, ev ui.InputEvent) {
	if sh == nil {
		return
	}
	if !a.sheetSwipeAllowed(sh) {
		sh.swipe.reset()
		return
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		sh.swipe.pointerDown(ev, sh.bodyRect)
	case ui.InputPointerUp:
		if dx, dy, ok := sh.swipe.pointerUp(ev); ok {
			if step, ok := swipeStep(dx, dy); ok {
				sh.swipe.pendingStep = step
			}
		}
	}
}

func (a *app) sheetSwipeTouches(sh *sheet, fingers []ui.Touch, textSelected bool) {
	if sh == nil {
		return
	}
	if textSelected {
		sh.swipe.touchID = 0
		return
	}
	if !a.sheetSwipeAllowed(sh) {
		sh.swipe.touchID = 0
		return
	}
	if dx, dy, ok := sh.swipe.touches(fingers, sh.bodyRect); ok {
		if step, ok := swipeStep(dx, dy); ok {
			a.sheetSwipeStep(sh, step)
		}
	}
}

// sheetSwipeStep moves d tabs along sh's row for a sideways swipe inside its
// page. Back past the first tab, 评论, there is no page: the sidebar goes.
func (a *app) sheetSwipeStep(sh *sheet, d int) {
	if sh == nil || a.sheet != sh {
		return
	}
	var order []sheetTab
	for _, t := range sheetTabOrder {
		if a.tabShows(t, sh.v) {
			order = append(order, t)
		}
	}
	at := -1
	for i, t := range order {
		if t == sh.tab {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	to := at + d
	if to >= 0 && to < len(order) {
		a.pickSheetTab(sh, order[to])
		return
	}
	if d < 0 && at == 0 && sh.tab == sheetTabComments {
		a.sheet = nil
	}
}

// 直播's interaction panels have no tabs to step through. A right swipe on
// 抖音's live chat or B站直播's chat puts the panel away, sliding out the
// way the finger moved as its close button does.
func (a *app) douyinLiveSwipeAllowed(chat *liveRoomView) bool {
	return chat != nil && chat == a.liveChat && !chat.hidden && !a.clear && a.isShortVideo() &&
		!a.sidebarSwipeBlocked() && chat.drawerBody.W > 0 && chat.drawerBody.H > 0
}

func (a *app) douyinLiveSwipePointer(chat *liveRoomView, ev ui.InputEvent) {
	if chat == nil {
		return
	}
	if !a.douyinLiveSwipeAllowed(chat) {
		chat.swipe.reset()
		return
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		chat.swipe.pointerDown(ev, chat.drawerBody)
	case ui.InputPointerUp:
		if dx, dy, ok := chat.swipe.pointerUp(ev); ok {
			if step, ok := swipeStep(dx, dy); ok && step < 0 {
				chat.swipe.pendingStep = step
			}
		}
	}
}

func (a *app) douyinLiveSwipeTouches(chat *liveRoomView, fingers []ui.Touch, textSelected bool) {
	if chat == nil {
		return
	}
	if textSelected {
		chat.swipe.touchID = 0
		return
	}
	if !a.douyinLiveSwipeAllowed(chat) {
		chat.swipe.touchID = 0
		return
	}
	if dx, dy, ok := chat.swipe.touches(fingers, chat.drawerBody); ok {
		if step, ok := swipeStep(dx, dy); ok && step < 0 {
			chat.hidden = true
		}
	}
}

func (a *app) douyinLiveSwipeSettle(c *ui.Context, root ui.Element, chat *liveRoomView) {
	if chat == nil {
		return
	}
	step := chat.swipe.pendingStep
	chat.swipe.pendingStep = 0
	if step >= 0 || root.HasTextSelection() || !a.douyinLiveSwipeAllowed(chat) {
		return
	}
	chat.hidden = true
	c.AnimationFrame()
}

func (a *app) biliLiveSwipeAllowed(lp *biliLivePlayer) bool {
	if lp == nil || a.mode != modeBili || a.bili == nil || a.bili.live != lp || !lp.drawerOpen ||
		!a.biliLivePlaying() || a.sidebarSwipeBlocked() || lp.drawerBody.W <= 0 || lp.drawerBody.H <= 0 {
		return false
	}
	if a.biliLiveShellFits(lp) && !a.shell.comments {
		return false
	}
	return true
}

func (a *app) biliLiveSwipePointer(lp *biliLivePlayer, ev ui.InputEvent) {
	if lp == nil {
		return
	}
	if !a.biliLiveSwipeAllowed(lp) {
		lp.drawerSwipe.reset()
		return
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		lp.drawerSwipe.pointerDown(ev, lp.drawerBody)
	case ui.InputPointerUp:
		if dx, dy, ok := lp.drawerSwipe.pointerUp(ev); ok {
			if step, ok := swipeStep(dx, dy); ok && step < 0 {
				lp.drawerSwipe.pendingStep = step
			}
		}
	}
}

func (a *app) biliLiveSwipeTouches(lp *biliLivePlayer, fingers []ui.Touch, textSelected bool) {
	if lp == nil {
		return
	}
	if textSelected {
		lp.drawerSwipe.touchID = 0
		return
	}
	if !a.biliLiveSwipeAllowed(lp) {
		lp.drawerSwipe.touchID = 0
		return
	}
	if dx, dy, ok := lp.drawerSwipe.touches(fingers, lp.drawerBody); ok {
		if step, ok := swipeStep(dx, dy); ok && step < 0 {
			lp.drawerOpen = false
		}
	}
}

func (a *app) biliLiveSwipeSettle(c *ui.Context, root ui.Element, lp *biliLivePlayer) {
	if lp == nil {
		return
	}
	step := lp.drawerSwipe.pendingStep
	lp.drawerSwipe.pendingStep = 0
	if step >= 0 || root.HasTextSelection() || !a.biliLiveSwipeAllowed(lp) {
		return
	}
	lp.drawerOpen = false
	c.AnimationFrame()
}

// MyLive's multi-room hub has the same interaction drawer beside its stage:
// a right swipe in it puts it away too.
func (a *app) liveHubChatCell(l *liveApp) *liveCell {
	if l == nil || !l.chatOpen || len(l.cells) == 0 {
		return nil
	}
	idx := l.focusedPlaySlot()
	if idx < 0 || idx >= len(l.cells) || l.cells[idx] == nil {
		return nil
	}
	return l.cells[idx]
}

func (a *app) liveHubSwipeAllowed(l *liveApp) bool {
	if a.mode != modeLive || a.ml != l || a.sidebarSwipeBlocked() {
		return false
	}
	cell := a.liveHubChatCell(l)
	return cell != nil && cell.chatBody.W > 0 && cell.chatBody.H > 0
}

func (a *app) liveHubSwipePointer(l *liveApp, ev ui.InputEvent) {
	if !a.liveHubSwipeAllowed(l) {
		if cell := a.liveHubChatCell(l); cell != nil {
			cell.chatSwipe.reset()
		}
		return
	}
	cell := a.liveHubChatCell(l)
	switch ev.Kind {
	case ui.InputPointerDown:
		cell.chatSwipe.pointerDown(ev, cell.chatBody)
	case ui.InputPointerUp:
		if dx, dy, ok := cell.chatSwipe.pointerUp(ev); ok {
			if step, ok := swipeStep(dx, dy); ok && step < 0 {
				cell.chatSwipe.pendingStep = step
			}
		}
	}
}

func (a *app) liveHubSwipeTouches(l *liveApp, fingers []ui.Touch, textSelected bool) {
	if textSelected {
		if cell := a.liveHubChatCell(l); cell != nil {
			cell.chatSwipe.touchID = 0
		}
		return
	}
	if !a.liveHubSwipeAllowed(l) {
		if cell := a.liveHubChatCell(l); cell != nil {
			cell.chatSwipe.touchID = 0
		}
		return
	}
	cell := a.liveHubChatCell(l)
	if dx, dy, ok := cell.chatSwipe.touches(fingers, cell.chatBody); ok {
		if step, ok := swipeStep(dx, dy); ok && step < 0 {
			l.chatOpen = false
		}
	}
}

func (a *app) liveHubSwipeSettle(c *ui.Context, root ui.Element, l *liveApp) {
	cell := a.liveHubChatCell(l)
	if cell == nil {
		return
	}
	step := cell.chatSwipe.pendingStep
	cell.chatSwipe.pendingStep = 0
	if step >= 0 || root.HasTextSelection() || !a.liveHubSwipeAllowed(l) {
		return
	}
	l.chatOpen = false
	c.AnimationFrame()
}
