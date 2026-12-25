package app

func (a *app) biliCloseChaptersOnEscape() bool {
	if a.mode != modeBili || a.hubUI.open || a.ttWeb.layout || a.brandMenuOpen || a.edge.open ||
		a.picViewer.open || a.upd.dialogOpen || a.settingsOpen || a.bili == nil {
		return false
	}
	if a.bili.loginOpen || a.bili.accountOpen {
		return false
	}
	bp := a.bili.player
	if bp == nil || bp.favOpen || !bp.chaptersOpen {
		return false
	}
	bp.chaptersOpen = false
	return true
}

// biliChaptersMenu draws the unified chapter split pill and scrollable chapter
// list popover for Bilibili videos that carry view_point chapters (#513).
