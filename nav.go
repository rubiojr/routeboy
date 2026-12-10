package main

import (
	"fyne.io/fyne/v2"

	"code.rbel.co/rubiojr/fade/components/base"
)

// subpage is a page over the main view, with its own title and a way back:
// About, the bookmarks of a list, the editor of one.
type subpage struct {
	title, subtitle string
	content         fyne.CanvasObject
	// refresh, when set, runs as the page shows again once the page over it
	// closes, or when what it shows changed.
	refresh func()
	// leave, when set, runs as the page closes.
	leave func()
}

// top is the page over the others, or nil when the main view shows.
func (p *pages) top() *subpage {
	if len(p.over) == 0 {
		return nil
	}
	return p.over[len(p.over)-1]
}

// push shows a page over the main view, or over the page shown, with a
// button back.
func (p *pages) push(sp *subpage) {
	if top := p.top(); top != nil {
		top.content.Hide()
	} else {
		h := p.w.Header
		p.mainTitle, p.mainTitleWidget = h.Title, h.TitleWidget
		p.menu.Hide()
		p.view.Hide()
		p.back.Show()
	}
	p.over = append(p.over, sp)
	p.reveal(sp)
}

// reveal puts a page in the window, under its title.
func (p *pages) reveal(sp *subpage) {
	h := p.w.Header
	h.Title, h.Subtitle, h.TitleWidget = sp.title, sp.subtitle, nil
	sp.content.Show()
	p.toasts.SetContent(sp.content)
	h.Refresh()
	base.Focus(p.w.Canvas(), p.back)
}

// retitle changes the title of a page, in the header too if it shows.
func (p *pages) retitle(sp *subpage, title, subtitle string) {
	sp.title, sp.subtitle = title, subtitle
	if p.top() == sp {
		h := p.w.Header
		h.Title, h.Subtitle = title, subtitle
		h.Refresh()
	}
}

// pop closes the page on top, back to the one under it or the main view.
func (p *pages) pop() {
	sp := p.top()
	if sp == nil {
		return
	}
	p.over = p.over[:len(p.over)-1]
	p.closePage(sp)
	if top := p.top(); top != nil {
		if top.refresh != nil {
			top.refresh()
		}
		p.reveal(top)
		return
	}
	p.showView()
}

// popAll closes every page, back to the main view.
func (p *pages) popAll() {
	if p.top() == nil {
		return
	}
	for p.top() != nil {
		sp := p.top()
		p.over = p.over[:len(p.over)-1]
		p.closePage(sp)
	}
	p.showView()
}

func (p *pages) closePage(sp *subpage) {
	if sp.leave != nil {
		sp.leave()
	}
	sp.content.Hide()
}

// showView puts the main view back, as it was before the first page opened.
func (p *pages) showView() {
	p.back.Hide()
	p.menu.Show()
	h := p.w.Header
	h.Title, h.TitleWidget = p.mainTitle, p.mainTitleWidget
	p.view.Show()
	p.toasts.SetContent(p.view)
	p.screen.describe(p.screen.title())
	h.Refresh()
	base.Focus(p.w.Canvas(), p.menu)
}

// refreshTop shows again what changed in the page on top.
func (p *pages) refreshTop() {
	if top := p.top(); top != nil && top.refresh != nil {
		top.refresh()
	}
}
