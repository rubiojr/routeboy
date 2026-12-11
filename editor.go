package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"

	"code.rbel.co/rubiojr/fade/components/boxedlist"
	"code.rbel.co/rubiojr/fade/components/button"
	"code.rbel.co/rubiojr/fade/components/preferences"
	"code.rbel.co/rubiojr/fade/components/togglegroup"
	"code.rbel.co/rubiojr/fade/icons"
)

// editor is the page that changes one bookmark. What changed is kept on the
// way back.
type editor struct {
	p   *pages
	was bookmark
	sub *subpage

	name, note *boxedlist.EntryRow
	list       *boxedlist.ComboRow
	symbol     *togglegroup.Group
	ids        []string
	// removed is set once the bookmark is removed, and nothing is kept.
	removed bool
}

// editBookmark opens the editor of a bookmark.
func (p *pages) editBookmark(b bookmark) {
	s := p.screen
	e := &editor{p: p, was: b}
	e.name = boxedlist.NewEntryRow("Name")
	e.name.Entry.SetText(b.Name)
	e.note = boxedlist.NewEntryRow("Note")
	e.note.Entry.SetText(b.Note)
	var names []string
	e.ids, names = listChoices(s.lists)
	e.list = boxedlist.NewComboRow("List", names, nil)
	e.list.DropDown.SetSelected(max(0, slices.Index(e.ids, s.listOf(b).ID)))
	e.symbol = newSymbolPicker(symbolOf(b, s.listOf(b)))

	coordinates := fmt.Sprintf("%.5f, %.5f", b.Position.Latitude, b.Position.Longitude)
	where := boxedlist.NewActionRow("Coordinates", coordinates)
	copied := button.NewIcon(icons.Raw("edit-copy"), func() { fyne.CurrentApp().Clipboard().SetContent(coordinates) })
	copied.Style, copied.Tooltip = button.Flat, "Copy Coordinates"
	where.AddSuffix(copied)
	move := boxedlist.NewActionRow("Move Pin", "Put it somewhere else on the map")
	move.AddSuffix(boxedlist.NewIcon(moveResource))
	move.SetActivatable(func() { p.movePin(e.was.Position) })
	details := boxedlist.New(where, move)
	if b.Elevation != nil {
		details.Add(boxedlist.NewActionRow("Elevation", fmt.Sprintf("%.0f m", *b.Elevation)))
	}
	if saved := savedFrom(b, time.Now()); saved != "" {
		details.Add(boxedlist.NewActionRow("Saved", saved))
	}
	show := boxedlist.NewActionRow("Show on Map", "")
	show.AddSuffix(boxedlist.NewIcon(icons.Raw("mark-location")))
	show.SetActivatable(func() { p.showBookmark(e.edited()) })
	details.Add(show)

	remove := boxedlist.NewButtonRow("Remove Bookmark", e.remove)
	remove.Style = boxedlist.ButtonDestructive
	page := preferences.New(
		preferences.NewGroup("", "", boxedlist.New(e.name, e.note)),
		preferences.NewGroup("List and Symbol", "", boxedlist.New(e.list, boxedlist.NewWidgetRow(e.symbol))),
		preferences.NewGroup("Details", "", details),
		preferences.NewGroup("", "", boxedlist.New(remove)),
	)
	e.sub = &subpage{title: "Edit Bookmark", subtitle: short(b.Name, nameLength), content: page, leave: e.keep}
	p.push(e.sub)
}

// listChoices are the lists a bookmark can be in, by ID and by name:
// Unsorted last.
func listChoices(lists []list) (ids, names []string) {
	for _, l := range lists {
		if l.ID != "" {
			ids, names = append(ids, l.ID), append(names, short(l.Name, nameLength))
		}
	}
	return append(ids, ""), append(names, unsortedName)
}

// edited is the bookmark as the editor has it now. A name left empty keeps
// the old one, and a symbol left alone stays as it was, following its list
// if it did.
func (e *editor) edited() bookmark {
	b := e.was
	if name := strings.TrimSpace(e.name.Entry.Text); name != "" {
		b.Name = name
	}
	b.Note = strings.TrimSpace(e.note.Entry.Text)
	if runes := []rune(b.Note); len(runes) > noteLength {
		b.Note = string(runes[:noteLength])
	}
	if i := e.list.DropDown.Selected; i >= 0 && i < len(e.ids) {
		b.List = e.ids[i]
	}
	before := symbolOf(e.was, e.p.screen.listOf(e.was))
	if chosen := symbols[e.symbol.Active].name; chosen != before {
		b.Symbol = chosen
	}
	return b
}

// keep saves what changed, as the editor closes.
func (e *editor) keep() {
	if e.removed {
		return
	}
	if changed := e.edited(); changed != e.was {
		e.p.replaceBookmark(e.was.Position, changed)
	}
}

// remove removes the bookmark and closes the editor.
func (e *editor) remove() {
	e.removed = true
	e.p.pop()
	e.p.removeWithUndo(e.was)
}

// savedFrom says when a bookmark was saved, and how.
func savedFrom(b bookmark, now time.Time) string {
	var parts []string
	if when := savedOn(b.Saved, now); when != "" {
		parts = append(parts, strings.ToUpper(when[:1])+when[1:])
	}
	if b.Source != "" {
		parts = append(parts, b.Source)
	}
	return strings.Join(parts, " · ")
}
