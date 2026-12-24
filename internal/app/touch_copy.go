package app

import "github.com/egoist/mygo/ui"

// touchCopyButton draws the copy action for text a finger chose by holding it
// still and dragging over it. It floats just above the selected text (below it
// where there is no room above) and keeps the focus on the text, so the
// selection stays highlighted while the button is pressed. Tapping it copies
// the selected run and puts the selection and the action away.
func (a *app) touchCopyButton(c *ui.Context, root ui.Element, copied func()) {
	if !root.TouchSelecting() {
		return
	}
	sel, ok := root.TouchSelectionBounds()
	if !ok {
		return
	}
	winW, winH := c.Size()
	const buttonW, buttonH, gap, margin = float32(76), float32(38), float32(10), float32(8)
	x := sel.X + sel.W/2 - buttonW/2
	y := sel.Y - buttonH - gap
	if y < margin {
		// Leave the handles hanging below the selection their room.
		y = sel.Y + sel.H + gap + 12
	}
	if y > winH-buttonH-margin {
		y = sel.Y - buttonH - gap
	}
	x = max(margin, min(x, winW-buttonW-margin))
	y = max(margin, min(y, winH-buttonH-margin))
	button := ui.ButtonBase(c.Key("touch-text-copy")).Absolute().Left(x).Top(y).Width(buttonW).Height(buttonH).
		ZIndex(90).Radius(buttonH/2).Background(pal.popover).Border(1, pal.popoverBd).
		Shadow(0, 6, 18, -4, pal.cardShadow).KeepFocus().Label(tl("复制"))
	if button.Hovered() || button.Pressed() {
		button.Background(pal.hover)
	}
	button.Children(func() {
		ui.Icon(c, iconCopy).Size(14, 14).TextColor(pal.strong)
		ui.Text(c, tl("复制")).FontSize(13.5).FontWeight(600).TextColor(pal.strong)
	})
	if button.Clicked() && root.CopyTouchSelection() {
		root.ClearTouchSelection()
		if copied != nil {
			copied()
		}
	}
}
