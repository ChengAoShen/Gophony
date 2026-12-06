package main

import "github.com/egoist/mygo/ui"

// playbackKeys declares the keys every Gophony window answers, as Music
// does: Space plays or pauses, Left and Right go back or forward 10
// seconds. Not while a text field has the focus, which types them.
//
// Space is declared on the window, for when nothing has the focus, and on
// root, which holds the focus wherever it is: there it comes before the
// focused control (a button would click again, a list would page).
// The arrows stay the window's, after a slider or list that moves on them.
func playbackKeys(c *ui.Context, root ui.Element, playPause func(), p *Player) {
	if c.FocusTakesText() {
		return
	}
	c.OnWindowShortcut(0, ui.KeySpace, playPause)
	root.OnShortcut(0, ui.KeySpace, playPause)
	c.OnWindowShortcut(0, ui.KeyRight, func() { p.SeekBy(10) })
	c.OnWindowShortcut(0, ui.KeyLeft, func() { p.SeekBy(-10) })
}
