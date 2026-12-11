package main

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"

	"code.rbel.co/rubiojr/fade/components/boxedlist"
	"code.rbel.co/rubiojr/fade/components/button"
	"code.rbel.co/rubiojr/fade/components/label"
	"code.rbel.co/rubiojr/fade/components/mapview"
	"code.rbel.co/rubiojr/fade/components/mapview/oms"
	"code.rbel.co/rubiojr/fade/components/toast"
	"code.rbel.co/rubiojr/fade/components/togglegroup"
	"code.rbel.co/rubiojr/fade/icons"
)

const (
	// nearbyDistance is how close a track passes to a place to be listed
	// with it, and nearbyKept how many are.
	nearbyDistance = 2000
	nearbyKept     = 5
	// hereDistance is close enough to say a track passes by the place.
	hereDistance = 25
)

// The numbers of a place, in the order of the grid.
const (
	placeElevation = iota
	placeAway
	placeCoordinates
)

var placeStatNames = [...]string{"Elevation", "From center", "Coordinates"}

// placeSheet shows a bookmark, or a place a search found, in the sheet over
// the map: what it is, where, and what can be done with it.
type placeSheet struct {
	p    *pages
	body fyne.CanvasObject

	badge           *fyne.Container
	title, subtitle *label.Label
	stats           [len(placeStatNames)]*label.Label
	note            *label.Label
	edit, remove    *button.Button
	copy, save      *button.Button
	nearby          *boxedlist.List
	nearbyTitle     *label.Label

	// saved is the bookmark shown, or place the place found when it isn't
	// saved. showing is set while the sheet shows either.
	saved   *bookmark
	place   *oms.Place
	showing bool

	// dropBody saves a place long-pressed, which dropped marks on the map,
	// with the name, list and symbol chosen.
	dropBody  fyne.CanvasObject
	dropWhere *label.Label
	dropName  *boxedlist.EntryRow
	// dropChips choose the list, the one of dropIDs at dropChosen.
	dropLists  *fyne.Container
	dropChips  []*chip
	dropIDs    []string
	dropChosen int
	dropSymbol *togglegroup.Group
	dropPicker *fyne.Container
	dropped    *oms.Place
	// dropElevation is the elevation of the place dropped, once known.
	dropElevation *float64

	// moveBody puts the bookmark moving where the crosshair is.
	moveBody  fyne.CanvasObject
	moveTitle *label.Label
	moving    *bookmark
	move      *button.Button
	actions   *fyne.Container
}

func newPlaceSheet(p *pages) *placeSheet {
	ps := &placeSheet{p: p, badge: container.NewStack(), nearby: boxedlist.New()}
	ps.title = label.NewStyled("", label.Title4)
	ps.title.Truncation = fyne.TextTruncateEllipsis
	ps.subtitle = label.NewStyled("", label.Caption)
	ps.subtitle.Dimmed = true
	ps.subtitle.Truncation = fyne.TextTruncateEllipsis
	header := container.NewBorder(nil, nil, container.NewCenter(ps.badge), nil,
		container.New(layout.NewCustomPaddedVBoxLayout(2), ps.title, ps.subtitle))

	tiles := make([]fyne.CanvasObject, len(placeStatNames))
	for i, name := range placeStatNames {
		ps.stats[i] = label.NewStyled("", label.Heading)
		caption := label.NewStyled(name, label.Caption)
		caption.Dimmed = true
		tiles[i] = container.New(layout.NewCustomPaddedVBoxLayout(0), ps.stats[i], caption)
	}
	ps.note = label.New("")
	ps.note.Wrapping = fyne.TextWrapWord

	ps.edit = button.NewWithIcon("Edit", icons.Raw("document-edit"), ps.editSaved)
	ps.copy = button.NewWithIcon("Copy", icons.Raw("edit-copy"), ps.copyCoordinates)
	ps.remove = button.NewWithIcon("Remove", icons.Raw("edit-delete"), ps.removeSaved)
	ps.remove.Style = button.Destructive
	ps.save = button.NewWithIcon("Save", icons.Raw("star-new"), ps.savePlace)
	ps.save.Style = button.Suggested
	ps.move = button.NewWithIcon("Move", moveResource, func() {
		if ps.saved != nil {
			ps.p.movePin(ps.saved.Position)
		}
	})
	ps.actions = container.NewGridWithColumns(2, ps.edit, ps.move, ps.save, ps.copy, ps.remove)

	ps.newDropBody()
	ps.newMoveBody()
	ps.nearbyTitle = label.NewStyled("Tracks Nearby", label.Heading)
	ps.body = container.New(layout.NewCustomPaddedLayout(0, sheetMargin, sheetMargin, sheetMargin),
		container.New(layout.NewCustomPaddedVBoxLayout(sheetMargin), header,
			container.NewGridWithColumns(3, tiles...), ps.note, ps.actions,
			container.New(layout.NewCustomPaddedVBoxLayout(headingGap), ps.nearbyTitle, ps.nearby)))
	return ps
}

// headingGap is the space between a heading and what it heads.
const headingGap = 6

// newDropBody lays out the sheet that saves a place long-pressed.
func (ps *placeSheet) newDropBody() {
	title := label.NewStyled("Save This Place", label.Title4)
	ps.dropWhere = label.NewStyled("", label.Caption)
	ps.dropWhere.Dimmed = true
	ps.dropName = boxedlist.NewEntryRow("Name")
	listTitle := label.NewStyled("List", label.Caption)
	listTitle.Dimmed = true
	ps.dropLists = container.NewStack()
	// The chips line up with the name; their shadows go past it.
	lists := container.New(layout.NewCustomPaddedVBoxLayout(2), listTitle,
		container.New(layout.NewCustomPaddedLayout(-chipShade, -chipShade, -chipShade, -chipShade), ps.dropLists))
	ps.dropPicker = container.NewCenter()
	cancel := button.New("Cancel", ps.p.closeSheet)
	save := button.NewStyled("Save", button.Suggested, ps.saveDropped)
	ps.dropBody = container.New(layout.NewCustomPaddedLayout(0, sheetMargin, sheetMargin, sheetMargin),
		container.New(layout.NewCustomPaddedVBoxLayout(sheetMargin),
			container.New(layout.NewCustomPaddedVBoxLayout(2), title, ps.dropWhere),
			boxedlist.New(ps.dropName), lists, ps.dropPicker,
			container.NewGridWithColumns(2, cancel, save)))
}

// newMoveBody lays out the sheet that puts a bookmark where the crosshair is.
func (ps *placeSheet) newMoveBody() {
	ps.moveTitle = label.NewStyled("", label.Title4)
	ps.moveTitle.Truncation = fyne.TextTruncateEllipsis
	how := label.NewStyled("Move the map until the crosshair is where it belongs.", label.Caption)
	how.Dimmed = true
	how.Wrapping = fyne.TextWrapWord
	cancel := button.New("Cancel", ps.p.closeSheet)
	done := button.NewStyled("Done", button.Suggested, ps.finishMove)
	ps.moveBody = container.New(layout.NewCustomPaddedLayout(0, sheetMargin, sheetMargin, sheetMargin),
		container.New(layout.NewCustomPaddedVBoxLayout(sheetMargin),
			container.New(layout.NewCustomPaddedVBoxLayout(2), ps.moveTitle, how),
			container.NewGridWithColumns(2, cancel, done)))
}

// startMove offers to put a bookmark where the crosshair is.
func (ps *placeSheet) startMove(b bookmark) {
	ps.moving = &b
	ps.moveTitle.SetText("Move " + short(b.Name, nameLength))
	ps.saved, ps.place = nil, nil
	ps.openWith(ps.moveBody)
	// The map moves under the sheet, which takes nothing it is given.
	ps.p.details.sheet.Modal = false
	ps.p.details.sheet.Refresh()
}

// finishMove puts the bookmark moving where the crosshair is, unless
// another bookmark is there, and shows it. Its elevation was the old
// spot's, so it goes.
func (ps *placeSheet) finishMove() {
	if ps.moving == nil {
		return
	}
	s := ps.p.screen
	was, moved := *ps.moving, *ps.moving
	center := s.m.Center()
	moved.Position.Latitude, moved.Position.Longitude = center.Latitude, center.Longitude
	if sameLocation(moved.Position, was.Position) {
		ps.stopMoving()
		ps.showBookmark(was)
		return
	}
	if slices.ContainsFunc(s.bookmarks, func(b bookmark) bool { return sameLocation(b.Position, moved.Position) }) {
		ps.p.notify(&toast.Toast{Title: "Another bookmark is there"})
		return
	}
	moved.Elevation = nil
	ps.stopMoving()
	if ps.p.replaceBookmark(was.Position, moved) {
		ps.showBookmark(moved)
		ps.p.fillElevation(moved.Position)
	}
}

// stopMoving puts the pin of the bookmark moving back on the map.
func (ps *placeSheet) stopMoving() {
	s := ps.p.screen
	ps.moving, s.moving = nil, nil
	ps.p.details.sheet.Modal = true
	ps.p.details.sheet.Refresh()
	_ = s.markPlaces(s.bookmarks, s.place)
	s.moved()
}

// symbolIndex is where a symbol is among those offered, the pin's if it is
// none of them.
func symbolIndex(name string) int {
	return max(0, slices.IndexFunc(symbols, func(s struct{ name, label string }) bool { return s.name == name }))
}

// showDropped marks a place long-pressed and offers to save it, in the list
// the map shows alone, if it does.
func (ps *placeSheet) showDropped(at mapview.Coordinate) {
	s := ps.p.screen
	if ps.moving != nil {
		return
	}
	ps.forgetDropped()
	where := fmt.Sprintf("%.5f, %.5f", at.Latitude, at.Longitude)
	ps.dropped = &oms.Place{Name: "Dropped Pin", Latitude: at.Latitude, Longitude: at.Longitude}
	s.place = ps.dropped
	_ = s.markPlaces(s.bookmarks, s.place)
	s.moved()
	ps.dropWhere.SetText("Long-pressed · " + where)
	ps.dropElevation = nil
	dropped := ps.dropped
	s.elevationOf(at.Latitude, at.Longitude, func(meters float64) {
		if ps.dropped != dropped {
			return // given up, or another pin dropped
		}
		ps.dropElevation = &meters
		ps.dropWhere.SetText(fmt.Sprintf("Long-pressed · %s · %.0f m", where, meters))
	})
	ps.dropName.Entry.SetText(where)
	var names []string
	ps.dropIDs, names = listChoices(s.lists)
	chosen := len(ps.dropIDs) - 1 // Unsorted
	if s.only != nil {
		if i := slices.Index(ps.dropIDs, *s.only); i >= 0 {
			chosen = i
		}
	}
	ps.dropChips = make([]*chip, len(ps.dropIDs))
	for i, id := range ps.dropIDs {
		ps.dropChips[i] = newChip(names[i], -1, colorOf(findList(s.lists, id).Color), func() { ps.chooseList(i) })
	}
	ps.dropChosen = chosen
	chooseChip(ps.dropChips, chosen)
	ps.dropLists.Objects = []fyne.CanvasObject{chipRow(ps.dropChips, chosen)}
	ps.dropLists.Refresh()
	ps.dropSymbol = newSymbolPicker(findList(s.lists, ps.dropIDs[chosen]).Symbol)
	ps.dropPicker.Objects = []fyne.CanvasObject{ps.dropSymbol}
	ps.dropPicker.Refresh()
	ps.saved, ps.place = nil, nil
	ps.openWith(ps.dropBody)
}

// chooseList chooses the list of the chip at i for the place long-pressed,
// and its symbol with it.
func (ps *placeSheet) chooseList(i int) {
	if i < 0 || i >= len(ps.dropIDs) {
		return
	}
	ps.dropChosen = i
	chooseChip(ps.dropChips, i)
	ps.dropSymbol.SetActive(symbolIndex(findList(ps.p.screen.lists, ps.dropIDs[i]).Symbol))
}

// saveDropped saves the place long-pressed as the sheet has it, then shows
// it as a bookmark.
func (ps *placeSheet) saveDropped() {
	dropped := ps.dropped
	if dropped == nil {
		return
	}
	s := ps.p.screen
	b := bookmark{Name: fmt.Sprintf("%.5f, %.5f", dropped.Latitude, dropped.Longitude), Saved: now(), Source: "Long press",
		Position: mapview.Position{Latitude: dropped.Latitude, Longitude: dropped.Longitude, Zoom: s.m.Center().Zoom}}
	if name := strings.TrimSpace(ps.dropName.Entry.Text); name != "" {
		b.Name = name
	}
	b.Elevation = ps.dropElevation
	if i := ps.dropChosen; i >= 0 && i < len(ps.dropIDs) {
		b.List = ps.dropIDs[i]
	}
	if symbol := symbols[ps.dropSymbol.Active].name; symbol != findList(s.lists, b.List).Symbol {
		b.Symbol = symbol
	}
	ps.forgetDropped()
	if ps.p.keep(b) {
		ps.showBookmark(s.bookmarks[0])
	}
}

// forgetDropped takes the pin of a place long-pressed off the map.
func (ps *placeSheet) forgetDropped() {
	if ps.dropped == nil {
		return
	}
	s := ps.p.screen
	if s.place == ps.dropped {
		s.place = nil
		_ = s.markPlaces(s.bookmarks, nil)
		s.moved()
	}
	ps.dropped, ps.dropElevation = nil, nil
}

// showBookmark shows a saved bookmark in the sheet.
func (ps *placeSheet) showBookmark(b bookmark) {
	ps.forgetDropped()
	s := ps.p.screen
	l := s.listOf(b)
	ps.saved, ps.place = &b, nil
	ps.fill(b.Name, l.Name, savedOn(b.Saved, time.Now()), symbolOf(b, l), colorOf(l.Color), b.Position, b.Elevation, b.Note)
	ps.edit.Show()
	ps.move.Show()
	ps.remove.Show()
	ps.save.Hide()
	ps.open()
}

// showPlace shows a place found by a search, which can be saved.
func (ps *placeSheet) showPlace(place oms.Place) {
	ps.forgetDropped()
	at := mapview.Position{Latitude: place.Latitude, Longitude: place.Longitude}
	ps.saved, ps.place = nil, &place
	ps.fill(place.Name, detail(place), "", placeSymbol(place), slate, at, nil, "")
	ps.edit.Hide()
	ps.move.Hide()
	ps.remove.Hide()
	ps.save.Show()
	ps.open()
}

// fill puts what is known of a place in the sheet.
func (ps *placeSheet) fill(name, kind, when, symbol string, fill color.Color, at mapview.Position, elevation *float64, note string) {
	ps.badge.Objects = []fyne.CanvasObject{newBadge(symbolIcon(symbol), fill)}
	ps.badge.Refresh()
	ps.title.SetText(name)
	subtitle := kind
	if when != "" {
		subtitle += " · saved " + when
	}
	ps.subtitle.SetText(subtitle)
	ps.stats[placeElevation].SetText("—")
	if elevation != nil {
		ps.stats[placeElevation].SetText(fmt.Sprintf("%.0f m", *elevation))
	}
	ps.stats[placeAway].SetText(distance(between(ps.p.screen.m.Center(), at)))
	ps.stats[placeCoordinates].SetText(fmt.Sprintf("%.4f, %.4f", at.Latitude, at.Longitude))
	ps.note.SetText(note)
	if note == "" {
		ps.note.Hide()
	} else {
		ps.note.Show()
	}
	ps.listNearby(at)
}

// open shows the sheet over the map, in place of the track's.
func (ps *placeSheet) open() { ps.openWith(ps.body) }

func (ps *placeSheet) openWith(body fyne.CanvasObject) {
	sheet := ps.p.details.sheet
	if !ps.showing || sheet.Sheet() != body {
		ps.showing = true
		sheet.SetSheet(body)
	}
	sheet.SetOpen(true)
}

// closed gives the sheet back to the track once it closes, and takes a
// pin dropped but not saved off the map.
func (ps *placeSheet) closed() {
	ps.forgetDropped()
	if ps.moving != nil {
		ps.stopMoving()
	}
	if !ps.showing {
		return
	}
	ps.showing = false
	ps.saved, ps.place = nil, nil
	ps.p.details.sheet.SetSheet(ps.p.details.body)
}

// position is where the place shown is.
func (ps *placeSheet) position() mapview.Position {
	if ps.saved != nil {
		return ps.saved.Position
	}
	if ps.place != nil {
		return mapview.Position{Latitude: ps.place.Latitude, Longitude: ps.place.Longitude}
	}
	return mapview.Position{}
}

func (ps *placeSheet) copyCoordinates() {
	at := ps.position()
	fyne.CurrentApp().Clipboard().SetContent(fmt.Sprintf("%.5f, %.5f", at.Latitude, at.Longitude))
}

func (ps *placeSheet) editSaved() {
	if ps.saved == nil {
		return
	}
	b := *ps.saved
	ps.p.closeSheet()
	ps.p.editBookmark(b)
}

func (ps *placeSheet) removeSaved() {
	if ps.saved == nil {
		return
	}
	b := *ps.saved
	ps.p.closeSheet()
	ps.p.removeWithUndo(b)
}

// savePlace saves the place shown, then shows it as a bookmark.
func (ps *placeSheet) savePlace() {
	if ps.place == nil {
		return
	}
	at := mapview.Position{Latitude: ps.place.Latitude, Longitude: ps.place.Longitude, Zoom: placeZoom(*ps.place)}
	b := placeBookmark(*ps.place, at)
	if ps.p.keep(b) {
		ps.showBookmark(ps.p.screen.bookmarks[0])
	}
}

// placeZoom is how close the map shows a place: a settlement from further
// away than a shop or a station.
func placeZoom(place oms.Place) float64 {
	if place.Category == "place" {
		return 13
	}
	return 16
}

// listNearby lists the tracks on the map that pass near a place.
func (ps *placeSheet) listNearby(at mapview.Position) {
	for _, row := range ps.nearby.Rows() {
		ps.nearby.Remove(row)
	}
	type near struct {
		t      *track
		meters float64
	}
	var found []near
	for _, t := range ps.p.tracks.shown {
		if t.shape == nil {
			continue
		}
		if d := nearest(at, t.shape.lines); d <= nearbyDistance {
			found = append(found, near{t, d})
		}
	}
	slices.SortStableFunc(found, func(a, b near) int { return compareFloat(a.meters, b.meters) })
	for _, n := range found[:min(len(found), nearbyKept)] {
		passes := "Passes here"
		if n.meters > hereDistance {
			passes = "Passes " + distance(n.meters) + " away"
		}
		if n.t.stats.Distance > 0 {
			passes += " · " + distance(n.t.stats.Distance)
		}
		row := boxedlist.NewActionRow(short(n.t.name, rowName), passes)
		row.SubtitleLines = 1
		row.AddPrefix(swatch(canvas.NewCircle(n.t.color)))
		t := n.t
		row.SetActivatable(func() {
			ps.p.closeSheet()
			ps.p.tracks.setCurrent(t)
			ps.p.fitTrack(t)
		})
		ps.nearby.Add(row)
	}
	if len(found) == 0 {
		ps.nearbyTitle.Hide()
		ps.nearby.Hide()
	} else {
		ps.nearbyTitle.Show()
		ps.nearby.Show()
	}
}

// nearest is how far in meters a place is from the nearest point of lines.
// Lines are measured flat around the place, which is close enough for the
// few kilometers that count.
func nearest(at mapview.Position, lines [][]mapview.Coordinate) float64 {
	const metersPerDegree = 111320.0
	scale := math.Cos(at.Latitude * math.Pi / 180)
	flat := func(c mapview.Coordinate) (x, y float64) {
		return math.Remainder(c.Longitude-at.Longitude, 360) * scale * metersPerDegree, (c.Latitude - at.Latitude) * metersPerDegree
	}
	best := math.Inf(1)
	for _, line := range lines {
		for i := range line {
			ax, ay := flat(line[i])
			bx, by := ax, ay
			if i+1 < len(line) {
				bx, by = flat(line[i+1])
			}
			best = min(best, toSegment(ax, ay, bx, by))
		}
	}
	return best
}

// toSegment is how far the origin is from the segment between a and b.
func toSegment(ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		t = max(0, min(1, -(ax*dx+ay*dy)/length))
	}
	return math.Hypot(ax+t*dx, ay+t*dy)
}

// tappedPin shows the bookmark or the place found whose pin was tapped.
func (p *pages) tappedPin(marker int) {
	s := p.screen
	if p.placeSheet.moving != nil {
		return // the map is putting a pin somewhere
	}
	if b, ok := s.pinned(marker); ok {
		p.placeSheet.showBookmark(b)
		return
	}
	if marker == s.placeMarker && s.place != nil {
		p.placeSheet.showPlace(*s.place)
	}
}
