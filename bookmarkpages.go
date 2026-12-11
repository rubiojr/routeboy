package main

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"code.rbel.co/rubiojr/fade/components/base"
	"code.rbel.co/rubiojr/fade/components/boxedlist"
	"code.rbel.co/rubiojr/fade/components/button"
	"code.rbel.co/rubiojr/fade/components/dropdown"
	"code.rbel.co/rubiojr/fade/components/entry"
	"code.rbel.co/rubiojr/fade/components/preferences"
	"code.rbel.co/rubiojr/fade/components/togglegroup"
	"code.rbel.co/rubiojr/fade/components/toggleswitch"
	"code.rbel.co/rubiojr/fade/icons"
	"code.rbel.co/rubiojr/fade/style"
)

// recentKept is how many of the bookmarks saved last the Bookmarks page lists.
const recentKept = 5

// badgeSize is the round picture of a list beside its name.
const badgeSize float32 = 32

// The orders the bookmarks of a list can be in, as sortings name them.
const (
	sortNearest = iota
	sortNewest
	sortName
)

var sortings = []string{"Nearest", "Newest", "Name"}

// newBookmarksPage lays out the Bookmarks page: the lists, and the bookmarks
// saved last.
func (p *pages) newBookmarksPage() fyne.CanvasObject {
	p.listsList, p.bookmarkList = boxedlist.New(), boxedlist.New()
	add := button.NewWithIcon("New List", icons.Raw("list-add"), p.newList)
	add.Style = button.Flat
	lists := preferences.NewGroup("Lists", "", p.listsList)
	lists.HeaderSuffix = add
	recent := preferences.NewGroup("Recently Saved", "Choose one to go back to it on the map.", p.bookmarkList)
	p.bookmarksPage = preferences.New(lists, recent)
	p.listsList.OnLayoutChanged = p.bookmarksPage.Refresh
	p.bookmarkList.OnLayoutChanged = p.bookmarksPage.Refresh
	return p.bookmarksPage
}

// listBookmarks shows the bookmarks as they are now, on the Bookmarks page
// and the page open over it.
func (p *pages) listBookmarks() {
	s := p.screen
	for _, row := range p.listsList.Rows() {
		p.listsList.Remove(row)
	}
	for _, row := range p.bookmarkList.Rows() {
		p.bookmarkList.Remove(row)
	}
	if p.bookmarkProblem != "" {
		row := boxedlist.NewActionRow("Bookmarks could not be saved or loaded", p.bookmarkProblem)
		row.SetIcon(icons.Raw("dialog-warning"))
		p.listsList.Add(row)
	}
	counts := s.counted()
	p.listsList.Add(p.listRow(list{}, len(s.bookmarks), true))
	for _, l := range s.lists {
		if l.ID != "" {
			p.listsList.Add(p.listRow(l, counts[l.ID], false))
		}
	}
	if counts[""] > 0 {
		p.listsList.Add(p.listRow(findList(s.lists, ""), counts[""], false))
	}

	if len(s.bookmarks) == 0 {
		p.bookmarkList.Add(boxedlist.NewActionRow("No bookmarks yet", "On the map, press Add bookmark to save its center."))
	}
	for _, b := range recent(s.bookmarks, recentKept) {
		row := p.bookmarkRow(b, true, false)
		row.SetActivatable(func() { p.showBookmark(b) })
		p.bookmarkList.Add(row)
	}
	if p.saved != nil {
		p.saved.SetBadge(len(s.bookmarks))
	}
	s.setFilters(s.lists)
	p.listPlaces()
	p.refreshTop()
}

// listRow is the row of a list, or of all bookmarks: choosing it opens the
// list, and its switch shows the list's pins on the map.
func (p *pages) listRow(l list, count int, all bool) *boxedlist.ActionRow {
	name, icon, fill := l.Name, symbolIcon(l.Symbol), color.Color(colorOf(l.Color))
	if all {
		name, icon, fill = "All Bookmarks", icons.Raw("starred"), style.Dark2
	}
	subtitle := placesCount(count)
	if !all && l.Hidden {
		subtitle += " · hidden"
	}
	row := boxedlist.NewActionRow(short(name, rowName), subtitle)
	row.AddPrefix(newBadge(icon, fill))
	if !all {
		id := l.ID
		shown := toggleswitch.New(func(on bool) { p.setHidden(id, !on) })
		shown.SetActive(!l.Hidden)
		row.AddSuffix(shown)
	}
	next := boxedlist.NewIcon(icons.Raw("go-next"))
	next.Dimmed = true
	row.AddSuffix(next)
	id := l.ID
	row.SetActivatable(func() { p.openList(id, all) })
	return row
}

// placesCount says how many places there are.
func placesCount(n int) string {
	switch n {
	case 0:
		return "No places"
	case 1:
		return "1 place"
	}
	return fmt.Sprintf("%d places", n)
}

// bookmarkRow is the row of a bookmark, in its list's color, with how far
// it is from the center of the map, on one line. withList adds its list and
// when it was saved, withNote its note.
func (p *pages) bookmarkRow(b bookmark, withList, withNote bool) *boxedlist.ActionRow {
	l := p.screen.listOf(b)
	var parts []string
	if withList {
		parts = append(parts, l.Name)
		if when := savedOn(b.Saved, time.Now()); when != "" {
			parts = append(parts, when)
		}
	}
	parts = append(parts, distance(between(p.screen.m.Center(), b.Position)))
	if b.Elevation != nil && !withList {
		parts = append(parts, fmt.Sprintf("%.0f m", *b.Elevation))
	}
	if note := strings.Join(strings.Fields(b.Note), " "); note != "" && withNote {
		parts = append(parts, short(note, rowName))
	}
	row := boxedlist.NewActionRow(short(b.Name, rowName), strings.Join(parts, " · "))
	row.SubtitleLines = 1
	icon := boxedlist.NewIcon(symbolIcon(symbolOf(b, l)))
	icon.Color = colorOf(l.Color)
	row.AddPrefix(icon)
	return row
}

// savedOn says briefly when a bookmark was saved: today, yesterday, a day of
// this year, or a date.
func savedOn(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	t, now = t.Local(), now.Local()
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local) }
	switch days := day(now).Sub(day(t)).Hours() / 24; {
	case days == 0:
		return "today"
	case days == 1:
		return "yesterday"
	case t.Year() == now.Year():
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}

// recent are the most bookmarks saved last, the latest first. Bookmarks
// saved before Routeboy kept the time keep their order, after the others.
func recent(saved []bookmark, most int) []bookmark {
	latest := slices.Clone(saved)
	slices.SortStableFunc(latest, func(a, b bookmark) int { return b.Saved.Compare(a.Saved) })
	return latest[:min(most, len(latest))]
}

// newBadge is a round picture of a list: its symbol in white on its color.
func newBadge(icon fyne.Resource, fill color.Color) fyne.CanvasObject {
	img := canvas.NewImageFromResource(base.Tinted(icon, color.White))
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSize(style.IconSize, style.IconSize))
	return container.NewGridWrap(fyne.NewSize(badgeSize, badgeSize),
		container.NewStack(canvas.NewCircle(fill), container.NewCenter(img)))
}

// listPage shows the bookmarks of one list, or of all of them, to search and
// sort, with the list's settings.
type listPage struct {
	p   *pages
	id  string
	all bool
	sub *subpage

	search *entry.Entry
	sort   *dropdown.DropDown
	places *boxedlist.List
	group  *preferences.Group
	page   *preferences.Page
	// shown is the switch that shows the list on the map.
	shown *boxedlist.SwitchRow
}

// openList opens the page of a list, or of all bookmarks.
func (p *pages) openList(id string, all bool) {
	lp := &listPage{p: p, id: id, all: all, places: boxedlist.New()}
	lp.search = entry.NewSearch("Search names and notes")
	lp.search.OnChanged = func(string) { lp.render() }
	lp.sort = dropdown.New(sortings, func(i int) {
		p.sortBy = i
		p.prefs.SetInt(sortKey, i)
		lp.render()
	})
	lp.sort.Flat = true
	lp.sort.SetSelected(p.sortBy)
	lp.group = preferences.NewGroup("Places", "Distances are from the center of the map.", lp.places)
	lp.group.HeaderSuffix = lp.sort
	groups := []*preferences.Group{lp.group}
	if settings := lp.settings(); settings != nil {
		groups = append(groups, preferences.NewGroup("List", "", settings))
	}
	lp.page = preferences.New(groups...)
	lp.places.OnLayoutChanged = lp.page.Refresh
	lp.sub = &subpage{content: container.NewBorder(container.New(clamp{}, lp.search), nil, nil, nil, lp.page), refresh: lp.render}
	lp.render()
	p.push(lp.sub)
}

// settings are the rows that change the list: whether it shows, its name,
// color and symbol, and deleting it.
func (lp *listPage) settings() *boxedlist.List {
	p := lp.p
	rows := boxedlist.New()
	if !lp.all {
		lp.shown = boxedlist.NewSwitchRow("Show on Map", "", func(on bool) { p.setHidden(lp.id, !on) })
		rows.Add(lp.shown)
	}
	if lp.id != "" && !lp.all {
		edit := boxedlist.NewActionRow("Name, Color and Symbol", "")
		next := boxedlist.NewIcon(icons.Raw("go-next"))
		next.Dimmed = true
		edit.AddSuffix(next)
		edit.SetActivatable(func() { p.editList(lp.id) })
		rows.Add(edit)
	}
	if export := p.exportRow(lp.id, lp.all); export != nil {
		rows.Add(export)
	}
	if lp.id != "" && !lp.all {
		remove := boxedlist.NewButtonRow("Delete List", func() { p.deleteList(lp.id) })
		remove.Style = boxedlist.ButtonDestructive
		rows.Add(remove)
	}
	if len(rows.Rows()) == 0 {
		return nil
	}
	return rows
}

// render shows the list as it is now: its title, whether it shows, and the
// bookmarks that match the search, in the order chosen.
func (lp *listPage) render() {
	count, ok := lp.title()
	if !ok {
		return // deleted, and the page is closing
	}
	p := lp.p
	for _, row := range lp.places.Rows() {
		lp.places.Remove(row)
	}
	matched := lp.matched()
	switch {
	case count == 0:
		lp.places.Add(boxedlist.NewActionRow("No places in this list", "Choose this list in the editor of a bookmark."))
	case len(matched) == 0:
		lp.places.Add(boxedlist.NewActionRow("No places match", "Search names and notes."))
	}
	for _, b := range matched {
		row := p.bookmarkRow(b, lp.all, true)
		show := button.NewIcon(icons.Raw("mark-location"), func() { p.showBookmark(b) })
		show.Style, show.Tooltip = button.Flat, "Show on Map"
		row.AddSuffix(show)
		row.SetActivatable(func() { p.editBookmark(b) })
		lp.places.Add(row)
	}
	lp.page.Refresh()
}

// title names the list in the header, with how many places it has, which
// it returns. It reports false once the list is gone.
func (lp *listPage) title() (count int, ok bool) {
	s := lp.p.screen
	title, hidden := "All Bookmarks", false
	if !lp.all {
		if lp.id != "" && !slices.ContainsFunc(s.lists, func(l list) bool { return l.ID == lp.id }) {
			return 0, false
		}
		l := findList(s.lists, lp.id)
		title, hidden = l.Name, l.Hidden
	}
	for _, b := range s.bookmarks {
		if lp.all || s.listOf(b).ID == lp.id {
			count++
		}
	}
	subtitle := placesCount(count)
	if hidden {
		subtitle += " · hidden on the map"
	}
	lp.p.retitle(lp.sub, short(title, nameLength), subtitle)
	if lp.shown != nil {
		lp.shown.Switch.SetActive(!hidden)
	}
	return count, true
}

// matched are the bookmarks of the list that have every word searched for,
// in the order chosen.
func (lp *listPage) matched() []bookmark {
	s := lp.p.screen
	words := strings.Fields(fold(lp.search.Text))
	var found []bookmark
	for _, b := range s.bookmarks {
		if (lp.all || s.listOf(b).ID == lp.id) && matches(fold(b.Name+" "+b.Note), words) {
			found = append(found, b)
		}
	}
	center := s.m.Center()
	switch lp.p.sortBy {
	case sortNearest:
		slices.SortStableFunc(found, func(a, b bookmark) int {
			return compareFloat(between(center, a.Position), between(center, b.Position))
		})
	case sortNewest:
		found = recent(found, len(found))
	case sortName:
		slices.SortStableFunc(found, func(a, b bookmark) int { return strings.Compare(fold(a.Name), fold(b.Name)) })
	}
	return found
}

func compareFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// newList makes a list and opens its settings.
func (p *pages) newList() {
	lists := slices.Clone(p.screen.lists)
	if slices.IndexFunc(lists, func(l list) bool { return l.ID == "" }) < 0 && len(lists) >= listsKept ||
		len(lists) > listsKept {
		p.bookmarkProblem = fmt.Sprintf("At most %d lists can be saved.", listsKept)
		p.listBookmarks()
		return
	}
	l := list{ID: newListID(lists), Name: freeName(lists), Color: freeColor(lists), Symbol: "pin"}
	if p.saveLists(append(lists, l)) {
		p.editList(l.ID)
	}
}

// freeName is a name for a new list that no list has.
func freeName(lists []list) string {
	name := "New List"
	for n := 2; slices.ContainsFunc(lists, func(l list) bool { return l.ID != "" && l.Name == name }); n++ {
		name = fmt.Sprintf("New List %d", n)
	}
	return name
}

// freeColor is the first color no list has, then the first again.
func freeColor(lists []list) string {
	for _, c := range listColors {
		if !slices.ContainsFunc(lists, func(l list) bool { return l.ID != "" && l.Color == c.name }) {
			return c.name
		}
	}
	return listColors[0].name
}

// deleteList puts the bookmarks of a list in Unsorted, drops the list and
// closes its page.
func (p *pages) deleteList(id string) {
	saved := slices.Clone(p.screen.bookmarks)
	for i := range saved {
		if saved[i].List == id {
			saved[i].List = ""
		}
	}
	lists := slices.DeleteFunc(slices.Clone(p.screen.lists), func(l list) bool { return l.ID == id })
	if p.saveBookmarks(saved) && p.saveLists(lists) {
		p.pop()
	}
}

// editList opens the settings of a list; they are kept on the way back.
func (p *pages) editList(id string) {
	l := findList(p.screen.lists, id)
	name := boxedlist.NewEntryRow("Name")
	name.Entry.SetText(l.Name)
	colors := newColorPicker(l.Color)
	symbol := newSymbolPicker(l.Symbol)
	page := preferences.New(
		preferences.NewGroup("", "", boxedlist.New(name)),
		preferences.NewGroup("Color", "Pins of the list take its color.", boxedlist.New(boxedlist.NewWidgetRow(colors.content))),
		preferences.NewGroup("Symbol", "Pins of the list show it, unless a bookmark has its own.", boxedlist.New(boxedlist.NewWidgetRow(symbol))),
	)
	sub := &subpage{title: "Edit List", subtitle: short(l.Name, nameLength), content: page}
	sub.leave = func() {
		lists := slices.Clone(p.screen.lists)
		i := slices.IndexFunc(lists, func(other list) bool { return other.ID == id })
		if i < 0 {
			return
		}
		changed := lists[i]
		if text := strings.TrimSpace(name.Entry.Text); text != "" {
			changed.Name = text
		}
		changed.Color, changed.Symbol = colors.chosen, symbols[symbol.Active].name
		if changed != lists[i] {
			lists[i] = changed
			p.saveLists(lists)
		}
	}
	p.push(sub)
}

// newSymbolPicker offers the symbols as a row of icons, with one chosen.
func newSymbolPicker(chosen string) *togglegroup.Group {
	g := togglegroup.New(nil, nil)
	for i, s := range symbols {
		g.AddIcon(symbolIcon(s.name))
		g.SetTooltip(i, s.label)
		if s.name == chosen {
			g.SetActive(i)
		}
	}
	return g
}

// colorPicker offers the colors of a list, one round button each.
type colorPicker struct {
	chosen  string
	buttons []*colorButton
	content fyne.CanvasObject
}

func newColorPicker(chosen string) *colorPicker {
	c := &colorPicker{chosen: colorName(chosen)}
	objects := make([]fyne.CanvasObject, len(listColors))
	for i, lc := range listColors {
		b := &colorButton{fill: lc.color, chosen: lc.name == c.chosen}
		b.onTapped = func() { c.choose(lc.name) }
		b.ExtendBaseWidget(b)
		c.buttons = append(c.buttons, b)
		objects[i] = b
	}
	c.content = container.NewGridWrap(fyne.NewSize(colorButtonSize, colorButtonSize), objects...)
	return c
}

// colorName is a known color name, slate for any other.
func colorName(name string) string {
	if slices.ContainsFunc(listColors, func(c struct {
		name  string
		color color.NRGBA
	}) bool {
		return c.name == name
	}) {
		return name
	}
	return "slate"
}

func (c *colorPicker) choose(name string) {
	c.chosen = name
	for i, b := range c.buttons {
		b.chosen = listColors[i].name == name
		b.Refresh()
	}
}

// colorButtonSize leaves a touch target around a color's dot.
const colorButtonSize float32 = 44

// colorButton is a round button of one color, ringed while it is chosen.
type colorButton struct {
	widget.BaseWidget
	fill     color.NRGBA
	chosen   bool
	onTapped func()
}

func (b *colorButton) Tapped(*fyne.PointEvent) {
	if b.onTapped != nil {
		b.onTapped()
	}
}

func (b *colorButton) Cursor() desktop.Cursor { return desktop.PointerCursor }

func (b *colorButton) CreateRenderer() fyne.WidgetRenderer {
	ring := canvas.NewCircle(color.Transparent)
	ring.StrokeWidth = 2
	dot := canvas.NewCircle(b.fill)
	check := canvas.NewImageFromResource(base.Tinted(icons.Raw("object-select"), color.White))
	r := &colorButtonRenderer{b: b, ring: ring, dot: dot, check: check}
	r.Refresh()
	return r
}

type colorButtonRenderer struct {
	b     *colorButton
	ring  *canvas.Circle
	dot   *canvas.Circle
	check *canvas.Image
}

func (r *colorButtonRenderer) Layout(size fyne.Size) {
	r.ring.Resize(fyne.NewSize(38, 38))
	r.ring.Move(fyne.NewPos((size.Width-38)/2, (size.Height-38)/2))
	r.dot.Resize(fyne.NewSize(30, 30))
	r.dot.Move(fyne.NewPos((size.Width-30)/2, (size.Height-30)/2))
	r.check.Resize(fyne.NewSize(style.IconSize, style.IconSize))
	r.check.Move(fyne.NewPos((size.Width-style.IconSize)/2, (size.Height-style.IconSize)/2))
}

func (r *colorButtonRenderer) MinSize() fyne.Size {
	return fyne.NewSize(colorButtonSize, colorButtonSize)
}

func (r *colorButtonRenderer) Refresh() {
	r.ring.StrokeColor = theme.Color(theme.ColorNameForeground)
	r.dot.FillColor = r.b.fill
	if r.b.chosen {
		r.ring.Show()
		r.check.Show()
	} else {
		r.ring.Hide()
		r.check.Hide()
	}
	r.ring.Refresh()
	r.dot.Refresh()
	r.check.Refresh()
}

func (r *colorButtonRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.ring, r.dot, r.check}
}

func (r *colorButtonRenderer) Destroy() {}
