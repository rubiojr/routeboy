package main

import (
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"code.rbel.co/rubiojr/fade/components/boxedlist"
	"code.rbel.co/rubiojr/fade/components/button"
	"code.rbel.co/rubiojr/fade/components/mapview"
	"code.rbel.co/rubiojr/fade/components/mapview/oms"
	"code.rbel.co/rubiojr/fade/components/mapview/store"
)

// fuente lies about 420 m east of the walk up Peñalara of the test folder.
var fuente = mapview.Position{Latitude: 40.41, Longitude: -3.695, Zoom: 15}

func TestTappingAPinOpensItsPlaceSheet(t *testing.T) {
	p, _, _ := loaded(t, 420, folder(t), test.NewApp())
	s, ps := p.screen, p.placeSheet
	penalara := byName(t, p.tracks, "Subida a Peñalara")
	test.Tap(penalara.row)
	settle(p.tracks, queues[p.tracks])
	ele := 1612.0
	if !p.saveLists([]list{{ID: "1", Name: "Water", Color: "blue", Symbol: "water"}}) ||
		!p.saveBookmarks([]bookmark{{Name: "Fuente", Position: fuente, List: "1", Note: "Cold", Elevation: &ele, Saved: now()}}) {
		t.Fatal(p.bookmarkProblem)
	}
	s.m.MoveTo(fuente)
	test.TapAt(s.m, s.m.Locate(fuente.Latitude, fuente.Longitude))
	if !p.details.sheet.IsOpen() || p.details.sheet.Sheet() != ps.body || ps.saved == nil {
		t.Fatal("tapping the pin did not open its sheet")
	}
	if ps.title.Text != "Fuente" || ps.subtitle.Text != "Water · saved today" || ps.note.Text != "Cold" ||
		ps.stats[placeElevation].Text != "1612 m" || ps.stats[placeAway].Text != "0 m" ||
		ps.stats[placeCoordinates].Text != "40.4100, -3.6950" {
		t.Fatalf("sheet shows %q, %q, %q, %q, %q, %q", ps.title.Text, ps.subtitle.Text, ps.note.Text,
			ps.stats[placeElevation].Text, ps.stats[placeAway].Text, ps.stats[placeCoordinates].Text)
	}
	if !ps.edit.Visible() || !ps.remove.Visible() || ps.save.Visible() {
		t.Fatal("a saved place offers the wrong actions")
	}
	rows := ps.nearby.Rows()
	if len(rows) != 1 || rows[0].(*boxedlist.ActionRow).Title != "Subida a Peñalara" ||
		!strings.HasPrefix(rows[0].(*boxedlist.ActionRow).Subtitle, "Passes 4") ||
		!strings.HasSuffix(rows[0].(*boxedlist.ActionRow).Subtitle, " away · "+distance(penalara.stats.Distance)) {
		t.Fatalf("tracks nearby: %d rows", len(rows))
	}

	test.Tap(ps.copy)
	if got := fyne.CurrentApp().Clipboard().Content(); got != "40.41000, -3.69500" {
		t.Errorf("copied %q", got)
	}
	test.Tap(ps.edit)
	if p.details.sheet.IsOpen() || p.top() == nil || p.top().title != "Edit Bookmark" {
		t.Fatal("Edit did not open the editor")
	}
	if p.details.sheet.Sheet() != p.details.body || ps.showing {
		t.Fatal("the track did not get its sheet back after Edit")
	}
	p.popAll()

	ps.showBookmark(s.bookmarks[0])
	test.Tap(ps.nearby.Rows()[0].(*boxedlist.ActionRow))
	if p.details.sheet.Sheet() != p.details.body || ps.showing {
		t.Fatal("the track did not get its sheet back after a track nearby was chosen")
	}

	ps.showBookmark(s.bookmarks[0])
	test.Tap(ps.remove)
	if len(s.bookmarks) != 0 || p.details.sheet.IsOpen() {
		t.Fatal("Remove kept the bookmark or the sheet")
	}
	if p.details.sheet.Sheet() != p.details.body || ps.showing {
		t.Fatal("the track did not get its sheet back after Remove")
	}
}

func TestAPlaceFoundCanBeSavedFromItsSheet(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s, ps := p.screen, p.placeSheet
	spring := oms.Place{Name: "Fuente de la Teja", Category: "amenity", Type: "drinking_water", Latitude: 40.42, Longitude: -3.71}
	s.visit(spring)
	if s.placeMarker != 0 {
		t.Fatalf("the place found is marker %d", s.placeMarker)
	}
	p.tappedPin(s.placeMarker)
	if ps.place == nil || ps.saved != nil || !ps.save.Visible() || ps.edit.Visible() || ps.subtitle.Text != detail(spring) {
		t.Fatal("the place found was not shown as unsaved")
	}
	test.Tap(ps.save)
	if len(s.bookmarks) != 1 || ps.saved == nil || ps.save.Visible() {
		t.Fatal("Save did not save the place")
	}
	b := s.bookmarks[0]
	if b.Name != spring.Name || b.Symbol != "water" || b.Source != "Search · drinking water" || b.Position.Zoom != 16 {
		t.Fatalf("saved %+v", b)
	}
	if s.placeMarker != -1 {
		t.Fatal("the place is marked twice")
	}
	p.details.sheet.OnChanged(false)
	p.tappedPin(5) // no such marker
	if ps.showing {
		t.Fatal("a tap on no pin opened the sheet")
	}
	p.tappedPin(0)
	if ps.saved == nil || ps.saved.Name != spring.Name {
		t.Fatal("the saved pin did not open as a bookmark")
	}
}

func TestStarsSaveSearchResultsAndPlaces(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	s.show([]oms.Place{prado, retiro}, nil)
	star := s.results.Rows()[0].(*boxedlist.ActionRow).Suffixes()[0].(*button.Button)
	if star.Disabled() || star.Icon.Name() != "non-starred-symbolic.svg" {
		t.Fatal("an unsaved result has no star to save it")
	}
	test.Tap(star)
	if len(s.bookmarks) != 1 || s.bookmarks[0].Name != prado.Name || !star.Disabled() || star.Icon.Name() != "starred-symbolic.svg" {
		t.Fatalf("saving a result: bookmarks %+v", s.bookmarks)
	}

	p.remember(retiro)
	p.remember(prado)
	rows := p.list.Rows()
	if !rows[0].(*boxedlist.ActionRow).Suffixes()[0].(*button.Button).Disabled() {
		t.Fatal("a saved place can be saved again from Places")
	}
	test.Tap(rows[1].(*boxedlist.ActionRow).Suffixes()[0].(*button.Button))
	if len(s.bookmarks) != 2 || s.bookmarks[0].Name != retiro.Name {
		t.Fatalf("saving from Places: bookmarks %+v", s.bookmarks)
	}
	if !p.list.Rows()[1].(*boxedlist.ActionRow).Suffixes()[0].(*button.Button).Disabled() {
		t.Fatal("Places did not show the place as saved")
	}
	p.removeBookmark(s.bookmarks[0])
	if p.list.Rows()[1].(*boxedlist.ActionRow).Suffixes()[0].(*button.Button).Disabled() {
		t.Fatal("a place removed from the bookmarks still shows as saved in Places")
	}
}

func TestProfilePointBecomesABookmark(t *testing.T) {
	p, _, _ := loaded(t, 420, folder(t), test.NewApp())
	penalara := byName(t, p.tracks, "Subida a Peñalara")
	test.Tap(penalara.row)
	settle(p.tracks, queues[p.tracks])
	d := p.details
	d.sheet.SetOpen(true)
	if d.keep.Visible() {
		t.Fatal("a point can be saved before one is picked")
	}
	profile := d.profile
	profile.MouseMoved(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(profile.Size().Width, 40)}})
	profile.MouseOut() // on the way to the button
	if !d.keep.Visible() || d.picked != 29 {
		t.Fatalf("picked %d after leaving the profile", d.picked)
	}
	test.Tap(d.keep)
	s := p.screen
	if len(s.bookmarks) != 1 || d.keep.Text != "Bookmarked" || !d.keep.Disabled() {
		t.Fatalf("bookmarks %+v, button %q", s.bookmarks, d.keep.Text)
	}
	b := s.bookmarks[0]
	if !strings.HasPrefix(b.Name, "Subida a Peñalara · km 3.") || b.Elevation == nil || *b.Elevation != 890 ||
		math.Abs(b.Position.Latitude-40.429) > 1e-9 || b.Source != "Track · Subida a Peñalara" {
		t.Fatalf("saved %+v", b)
	}
	d.sheet.OnChanged(false)
	if d.keep.Visible() || d.picked != -1 {
		t.Fatal("closing the sheet left the point picked")
	}
}

func TestNearestMeasuresTheWayToALine(t *testing.T) {
	line := [][]mapview.Coordinate{{{Latitude: 40.0, Longitude: -3.0}, {Latitude: 40.01, Longitude: -3.0}}}
	for _, c := range []struct {
		at   mapview.Position
		want float64
	}{
		{mapview.Position{Latitude: 40.005, Longitude: -3.0}, 0},
		{mapview.Position{Latitude: 40.005, Longitude: -2.99}, 853}, // 0.01° of longitude at 40° N
		{mapview.Position{Latitude: 40.02, Longitude: -3.0}, 1113},  // past the end
		{mapview.Position{Latitude: 39.99, Longitude: -3.0}, 1113},  // before the start
	} {
		if got := nearest(c.at, line); math.Abs(got-c.want) > 2 {
			t.Errorf("from %+v: %.0f m, want %.0f", c.at, got, c.want)
		}
	}
	if got := nearest(fuente, [][]mapview.Coordinate{{{Latitude: 40.41, Longitude: -3.7}}}); math.Abs(got-424) > 2 {
		t.Errorf("to a single point: %.0f m", got)
	}
	if !math.IsInf(nearest(fuente, nil), 1) {
		t.Error("no lines are not infinitely far")
	}
}
