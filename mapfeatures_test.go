package main

import (
	"errors"
	"testing"

	"fyne.io/fyne/v2/test"

	"code.rbel.co/rubiojr/fade/components/boxedlist"
	"code.rbel.co/rubiojr/fade/components/button"
	"code.rbel.co/rubiojr/fade/components/mapview"
	"code.rbel.co/rubiojr/fade/components/mapview/oms"
	"code.rbel.co/rubiojr/fade/components/mapview/store"
	"code.rbel.co/rubiojr/fade/components/toast"
)

func TestLongPressDropsAPinToSave(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s, ps := p.screen, p.placeSheet
	if !p.saveLists([]list{{ID: "1", Name: "Water", Color: "blue", Symbol: "water"}}) {
		t.Fatal(p.bookmarkProblem)
	}
	if s.m.OnLongPressed == nil {
		t.Fatal("the map takes no long press")
	}
	at := mapview.Coordinate{Latitude: 40.42, Longitude: -3.71}
	s.m.OnLongPressed(at)
	if ps.dropped == nil || s.place != ps.dropped || s.placeMarker != 0 || p.details.sheet.Sheet() != ps.dropBody || !p.details.sheet.IsOpen() {
		t.Fatal("a long press did not drop a pin and offer to save it")
	}
	if ps.dropName.Entry.Text != "40.42000, -3.71000" || ps.dropWhere.Text != "Long-pressed · 40.42000, -3.71000" ||
		len(ps.dropChips) != 2 || ps.dropChips[ps.dropChosen].name != unsortedName || !ps.dropChips[1].chosen ||
		ps.dropChips[0].dot != colorOf("blue") {
		t.Fatalf("name %q, %q, list %d of %d", ps.dropName.Entry.Text, ps.dropWhere.Text, ps.dropChosen, len(ps.dropChips))
	}
	test.Tap(find[*button.Button](t, ps.dropBody, "Cancel"))
	if p.details.sheet.IsOpen() || s.place != nil || s.placeMarker != -1 || ps.dropped != nil || p.details.sheet.Sheet() != p.details.body {
		t.Fatal("cancelling left the dropped pin")
	}

	id := "1"
	s.only = &id // the map shows Water alone
	s.m.OnLongPressed(at)
	if ps.dropChips[ps.dropChosen].name != "Water" || !ps.dropChips[0].chosen || symbols[ps.dropSymbol.Active].name != "water" {
		t.Fatal("a pin dropped while Water shows alone is not offered to Water")
	}
	test.Tap(ps.dropChips[1]) // Unsorted
	if symbols[ps.dropSymbol.Active].name != "pin" || ps.dropChosen != 1 || !ps.dropChips[1].chosen || ps.dropChips[0].chosen {
		t.Fatal("the symbol did not follow the list chosen")
	}
	test.Tap(ps.dropChips[0])
	ps.dropSymbol.SetActive(5) // shelter
	ps.dropName.Entry.SetText("  Refugio  ")
	s.only = nil
	test.Tap(find[*button.Button](t, ps.dropBody, "Save"))
	if len(s.bookmarks) != 1 || ps.dropped != nil || ps.saved == nil || p.details.sheet.Sheet() != ps.body {
		t.Fatal("Save did not save the dropped pin")
	}
	b := s.bookmarks[0]
	if b.Name != "Refugio" || b.List != "1" || b.Symbol != "shelter" || b.Source != "Long press" ||
		b.Position.Latitude != at.Latitude || b.Position.Zoom != s.m.Center().Zoom {
		t.Fatalf("saved %+v", b)
	}
	if s.place != nil {
		t.Fatal("the dropped pin stayed beside the bookmark")
	}
}

func TestPinsShowTheirSymbolAndGroup(t *testing.T) {
	lists := []list{{ID: "1", Name: "Water", Color: "blue", Symbol: "water"}}
	saved := []bookmark{{Name: "A", Position: sol, List: "1"}, {Name: "B", Position: madrid, Symbol: "fuel"}, {Name: "C", Position: madrid}}
	markers, _ := pins(saved, lists, nil)
	if markers[0].Icon == nil || markers[0].Icon.Name() != symbolIcon("water").Name() ||
		markers[1].Icon == nil || markers[1].Icon.Name() != symbolIcon("fuel").Name() || markers[2].Icon != nil {
		t.Fatalf("pin icons %v, %v, %v", markers[0].Icon, markers[1].Icon, markers[2].Icon)
	}
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	if !p.screen.m.ClusterPins {
		t.Fatal("pins that overlap are not grouped")
	}
}

func TestRemovingABookmarkCanBeUndone(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	saved := []bookmark{{Name: "First", Position: sol, Note: "kept"}, {Name: "Second", Position: madrid}}
	if !p.saveBookmarks(saved) {
		t.Fatal(p.bookmarkProblem)
	}
	p.openList("", true)
	p.editBookmark(s.bookmarks[0])
	test.Tap(find[*boxedlist.ButtonRow](t, p.top().content, "Remove Bookmark"))
	shown := p.toasts.Toast()
	if len(s.bookmarks) != 1 || shown == nil || shown.Title != "Removed First" || shown.Button != "Undo" {
		t.Fatalf("bookmarks %d, toast %+v", len(s.bookmarks), shown)
	}
	if p.toasts.Content() != p.top().content {
		t.Fatal("the toast does not show over the list it went back to")
	}
	shown.OnButton()
	if len(s.bookmarks) != 2 || s.bookmarks[0].Name != "First" || s.bookmarks[0].Note != "kept" {
		t.Fatalf("undo restored %+v", s.bookmarks)
	}

	p.popAll()
	p.placeSheet.showBookmark(s.bookmarks[1])
	test.Tap(p.placeSheet.remove)
	undo := p.toasts.Toast().OnButton
	if !p.keep(bookmark{Name: "Here now", Position: madrid}) {
		t.Fatal(p.bookmarkProblem)
	}
	undo()
	if len(s.bookmarks) != 2 || s.bookmarks[0].Name != "Here now" {
		t.Fatalf("undo put a bookmark over another: %+v", s.bookmarks)
	}
	p.removeWithUndo(bookmark{Name: "Nowhere", Position: mapview.Position{Latitude: 1, Longitude: 1, Zoom: 3}})
	if len(s.bookmarks) != 2 {
		t.Fatal("removing a bookmark that isn't there changed the others")
	}
}

func TestThePlaceSheetGoesWhenNoTrackIsLeft(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	ps := p.placeSheet
	p.screen.m.OnLongPressed(mapview.Coordinate{Latitude: 40.42, Longitude: -3.71})
	if !ps.showing {
		t.Fatal("a long press did not open the sheet")
	}
	if err := p.drawTracks(); err != nil {
		t.Fatal(err)
	}
	if p.details.sheet.IsOpen() || ps.showing || ps.dropped != nil || p.details.sheet.Sheet() != p.details.body {
		t.Fatal("the sheet closed with no track but kept the dropped pin")
	}
}

func TestMovingAPinPutsTheBookmarkWhereTheCrosshairIs(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s, ps := p.screen, p.placeSheet
	ele := 1612.0
	saved := now()
	b := bookmark{Name: "Fuente", Position: fuente, Note: "Cold", Elevation: &ele, Saved: saved}
	if !p.saveBookmarks([]bookmark{b, {Name: "Other", Position: sol}}) {
		t.Fatal(p.bookmarkProblem)
	}
	p.editBookmark(b)
	test.Tap(find[*boxedlist.ActionRow](t, p.top().content, "Move Pin"))
	if p.top() != nil || !p.details.sheet.IsOpen() || p.details.sheet.Sheet() != ps.moveBody || s.moving == nil {
		t.Fatal("Move Pin did not leave the editor for the map")
	}
	if c := s.m.Center(); between(c, fuente) > 1 {
		t.Fatalf("the map is %v m from the pin moved", between(c, fuente))
	}
	if len(s.marked) != 1 || s.bookmarks[s.marked[0]].Name != "Other" {
		t.Fatal("the pin being moved stays on the map")
	}
	if p.details.sheet.Modal {
		t.Fatal("the sheet keeps the map from moving")
	}
	p.tappedPin(0)
	s.m.OnLongPressed(mapview.Coordinate{Latitude: 40.42, Longitude: -3.71})
	if p.details.sheet.Sheet() != ps.moveBody || ps.moving == nil || ps.dropped != nil {
		t.Fatal("a tap or a long press on the map left the pin moving")
	}
	test.Tap(find[*button.Button](t, ps.moveBody, "Cancel"))
	if p.details.sheet.IsOpen() || s.moving != nil || ps.moving != nil || len(s.marked) != 2 || s.bookmarks[0].Position != fuente ||
		!p.details.sheet.Modal {
		t.Fatal("Cancel did not leave the pin where it was")
	}

	ps.showBookmark(s.bookmarks[0])
	if !ps.move.Visible() {
		t.Fatal("a bookmark's sheet offers no Move")
	}
	test.Tap(ps.move)
	s.m.MoveTo(sol) // onto the other bookmark
	test.Tap(find[*button.Button](t, ps.moveBody, "Done"))
	if ps.moving == nil || s.bookmarks[0].Position != fuente {
		t.Fatal("the pin moved onto another bookmark")
	}
	there := mapview.Position{Latitude: 40.415, Longitude: -3.699, Zoom: 13}
	s.m.MoveTo(there)
	test.Tap(find[*button.Button](t, ps.moveBody, "Done"))
	moved := s.bookmarks[0]
	if between(moved.Position, there) > 1 || moved.Position.Zoom != fuente.Zoom || moved.Name != "Fuente" ||
		moved.Note != "Cold" || !moved.Saved.Equal(saved) || moved.Elevation != nil {
		t.Fatalf("moved to %+v", moved)
	}
	if s.moving != nil || ps.moving != nil || len(s.marked) != 2 || ps.saved == nil || ps.saved.Position != moved.Position ||
		p.details.sheet.Sheet() != ps.body {
		t.Fatal("the moved bookmark is not shown in its sheet")
	}
	ps.showPlace(oms.Place{Name: "Found", Latitude: 40.4, Longitude: -3.7})
	if ps.move.Visible() {
		t.Fatal("a place found offers Move")
	}
}

func TestPlacesSavedWithoutAnElevationGetOne(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s, ps := p.screen, p.placeSheet
	heights := s.places.(*index)
	heights.setHeight(1744.4, nil)
	q := &queue{}
	s.do, results[s] = q.do, q
	t.Cleanup(func() { delete(results, s) })

	at := mapview.Coordinate{Latitude: 40.42, Longitude: -3.71}
	s.m.OnLongPressed(at)
	if ps.dropWhere.Text != "Long-pressed · 40.42000, -3.71000" {
		t.Fatalf("before the elevation came: %q", ps.dropWhere.Text)
	}
	searched(s)
	if ps.dropWhere.Text != "Long-pressed · 40.42000, -3.71000 · 1744 m" {
		t.Fatalf("with the elevation: %q", ps.dropWhere.Text)
	}
	test.Tap(find[*button.Button](t, ps.dropBody, "Save"))
	if b := s.bookmarks[0]; b.Elevation == nil || *b.Elevation != 1744.4 {
		t.Fatalf("saved %+v", b)
	}
	asked := heights.heights
	searched(s)
	if heights.heights != asked {
		t.Fatal("a bookmark with an elevation asked for one")
	}

	// The star saves the center, whose elevation comes after.
	s.m.MoveTo(sol)
	heights.setHeight(650, nil)
	test.Tap(s.addBookmark)
	if b := s.bookmarks[0]; b.Elevation != nil {
		t.Fatalf("the center came with an elevation at once: %+v", b)
	}
	searched(s)
	if b := s.bookmarks[0]; b.Name == "" || b.Elevation == nil || *b.Elevation != 650 {
		t.Fatalf("the center saved has no elevation: %+v", b)
	}

	// One given an elevation before the answer came keeps its own.
	s.m.MoveTo(madrid)
	test.Tap(s.addBookmark)
	own, center := 12.0, s.bookmarks[0]
	center.Elevation = &own
	if !p.replaceBookmark(center.Position, center) {
		t.Fatal(p.bookmarkProblem)
	}
	searched(s)
	if b := s.bookmarks[0]; b.Elevation == nil || *b.Elevation != 12 {
		t.Fatalf("an elevation came over the bookmark's own: %+v", b)
	}

	// A pin moved gets the elevation of where it went.
	heights.setHeight(990, nil)
	p.movePin(s.bookmarks[0].Position)
	s.m.MoveTo(mapview.Position{Latitude: 40.45, Longitude: -3.75, Zoom: 14})
	test.Tap(find[*button.Button](t, ps.moveBody, "Done"))
	searched(s)
	if b := s.bookmarks[0]; b.Elevation == nil || *b.Elevation != 990 || ps.stats[placeElevation].Text != "990 m" {
		t.Fatalf("moved: %+v, the sheet says %q", b, ps.stats[placeElevation].Text)
	}

	// A dropped pin given up before its elevation came hears nothing.
	s.m.OnLongPressed(mapview.Coordinate{Latitude: 40.43, Longitude: -3.72})
	p.closeSheet()
	searched(s)
	if ps.dropped != nil || ps.dropElevation != nil {
		t.Fatal("the elevation of a pin given up came")
	}
	heights.setHeight(0, errors.New("no terrain"))
	s.m.OnLongPressed(at)
	searched(s)
	if ps.dropWhere.Text != "Long-pressed · 40.42000, -3.71000" {
		t.Fatalf("without an elevation: %q", ps.dropWhere.Text)
	}
}

func TestToastsKeepClearOfTheBars(t *testing.T) {
	p, view, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	if !p.saveBookmarks([]bookmark{{Name: "Fuente", Position: fuente}, {Name: "Sol", Position: sol}}) {
		t.Fatal(p.bookmarkProblem)
	}
	bar := view.Size().Height - p.stack.Size().Height
	if bar <= 0 {
		t.Fatal("a narrow window has no bar of pages")
	}
	p.removeWithUndo(s.bookmarks[0])
	if p.toasts.Toast() == nil || p.toasts.Bottom() != bar {
		t.Fatalf("the toast keeps %v clear over a bar %v high", p.toasts.Bottom(), bar)
	}

	// Over the map, a sheet open counts too.
	p.movePin(s.bookmarks[0].Position)
	s.m.MoveTo(sol) // where the bookmark is: no room
	s.m.MoveTo(s.bookmarks[0].Position)
	p.placeSheet.finishMove()
	p.notify(&toast.Toast{Title: "Over the sheet"})
	if want := bar + p.details.sheet.SheetHeight(); p.toasts.Bottom() != want || want <= bar {
		t.Fatalf("over an open sheet the toast keeps %v clear, want %v", p.toasts.Bottom(), want)
	}

	// A page over the main view has no bars.
	p.closeSheet()
	p.editBookmark(s.bookmarks[0])
	p.notify(&toast.Toast{Title: "Over a page"})
	if p.toasts.Bottom() != 0 {
		t.Fatalf("over a page the toast keeps %v clear", p.toasts.Bottom())
	}
}
