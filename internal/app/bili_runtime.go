package app

// B 站单窗口播放器的运行时接线：声音、倍速、提示与返回浏览页。
// 独立视频窗口已删除，这些能力统一作用于主窗口的当前播放器。

func (b *biliApp) ownsPlayer(bp *biliPlayer) bool {
	return b != nil && bp != nil && b.player == bp
}

func (b *biliApp) allPlayers() []*biliPlayer {
	if b == nil || b.player == nil {
		return nil
	}
	return []*biliPlayer{b.player}
}

func (a *app) biliSoundFor(bp *biliPlayer) (float64, bool) { return a.sound(modeBili) }

func (a *app) biliRateFor(bp *biliPlayer) float64 { return a.rateOf(modeBili) }

func (a *app) biliResetSpeedToDefault(bp *biliPlayer) {
	def := a.defaultSpeedOf(modeBili)
	if def <= 0 {
		return
	}
	a.setSpeed(modeBili, def)
}

func (a *app) biliNotify(bp *biliPlayer, msg string) { a.toast = msg }

func (a *app) biliFocusMainForBrowse() {
	if a.mode != modeBili {
		a.switchMode(modeBili)
	}
	a.showMain()
}

func (a *app) biliDanmakuLayerKey(_ any) string { return "bili-danmaku-layer" }
