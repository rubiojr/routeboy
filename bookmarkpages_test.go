package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"code.rbel.co/rubiojr/fade/components/boxedlist"
	"code.rbel.co/rubiojr/fade/components/button"
	"code.rbel.co/rubiojr/fade/components/dropdown"
	"code.rbel.co/rubiojr/fade/components/entry"
	"code.rbel.co/rubiojr/fade/components/mapview"
	"code.rbel.co/rubiojr/fade/components/mapview/oms"
	"code.rbel.co/rubiojr/fade/components/mapview/store"
	"code.rbel.co/rubiojr/fade/components/togglegroup"
	"code.rbel.co/rubiojr/fade/components/toggleswitch"
)

// objects are a canvas object and everything drawn in it.
func objects(o fyne.CanvasObject) []fyne.CanvasObject {
	all := []fyne.CanvasObject{o}
	switch x := o.(type) {
	case *fyne.Container:
		for _, c := range x.Objects {
			all = append(all, objects(c)...)
		}
	case fyne.Widget:
		for _, c := range test.WidgetRenderer(x).Objects() {
			all = append(all, objects(c)...)
		}
	}
	return all
}

// titleOf is the title of a row or the text of a button.
func titleOf(o fyne.CanvasObject) string {
	switch r := o.(type) {
	case *boxedlist.ActionRow:
		return r.Title
	case *boxedlist.ButtonRow:
		return r.Title
	case *boxedlist.SwitchRow:
		return r.Title
	case *boxedlist.ComboRow:
		return r.Title
	case *boxedlist.EntryRow:
		return r.Title
	case *button.Button:
		return r.Text
	}
	return ""
}

// find is the object of a type with a title drawn in another.
func find[T fyne.CanvasObject](t *testing.T, in fyne.CanvasObject, title string) T {
	t.Helper()
	for _, o := range objects(in) {
		if found, ok := o.(T); ok && titleOf(o) == title {
			return found
		}
	}
	var none T
	t.Fatalf("no %T titled %q", none, title)
	return none
}

// all are the objects of a type drawn in another, in the order drawn.
func all[T fyne.CanvasObject](in fyne.CanvasObject) []T {
	var found []T
	for _, o := range objects(in) {
		if x, ok := o.(T); ok {
			found = append(found, x)
		}
	}
	return found
}

// titles are the titles of the action rows drawn in an object.
func titles(in fyne.CanvasObject) []string {
	var names []string
	for _, r := range all[*boxedlist.ActionRow](in) {
		names = append(names, r.Title)
	}
	return names
}

var sol = mapview.Position{Latitude: 40.4169, Longitude: -3.7035, Zoom: 15}

func TestOldBookmarksLoadIntoUnsorted(t *testing.T) {
	a := test.NewApp()
	a.Preferences().SetString(bookmarksKey, `[{"name":"Old","position":{"Latitude":40.4153,"Longitude":-3.6845,"Zoom":14}}]`)
	p, _, _ := openedWith(t, 420, store.NewMemory(1<<20), t.TempDir(), a)
	s := p.screen
	if len(s.bookmarks) != 1 || s.bookmarks[0].Name != "Old" || s.listOf(s.bookmarks[0]).Name != unsortedName {
		t.Fatalf("bookmarks %+v", s.bookmarks)
	}
	if got := titles(p.bookmarksPage); !slices.Contains(got, "All Bookmarks") || !slices.Contains(got, unsortedName) || !slices.Contains(got, "Old") {
		t.Fatalf("Bookmarks page shows %q", got)
	}
	markers, _ := pins(s.bookmarks, s.lists, nil)
	if len(markers) != 1 || markers[0].Color != slate {
		t.Fatalf("pins %+v, want one in Unsorted's color", markers)
	}
}

func TestListsColorPinsAndHideThem(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	s.visit(prado)
	test.Tap(s.addBookmark)
	s.visit(retiro)
	test.Tap(s.addBookmark)

	test.Tap(find[*button.Button](t, p.bookmarksPage, "New List"))
	if p.top() == nil || p.top().title != "Edit List" {
		t.Fatal("New List did not open the new list's settings")
	}
	find[*boxedlist.EntryRow](t, p.top().content, "Name").Entry.SetText("Museums")
	colors := all[*colorButton](p.top().content)
	test.Tap(colors[4])
	p.pop()
	if len(s.lists) != 1 || s.lists[0].Name != "Museums" || s.lists[0].Color != "red" {
		t.Fatalf("lists %+v", s.lists)
	}

	museo := s.bookmarks[slices.IndexFunc(s.bookmarks, func(b bookmark) bool { return b.Name == prado.Name })]
	p.editBookmark(museo)
	find[*boxedlist.ComboRow](t, p.top().content, "List").DropDown.SetSelected(0)
	p.pop()
	markers, marked := pins(s.bookmarks, s.lists, nil)
	for i, m := range markers {
		want := slate
		if s.bookmarks[marked[i]].Name == prado.Name {
			want = colorOf("red")
		}
		if m.Color != want {
			t.Fatalf("pin of %q in %v, want %v", s.bookmarks[marked[i]].Name, m.Color, want)
		}
	}

	row := find[*boxedlist.ActionRow](t, p.bookmarksPage, "Museums")
	if row.Subtitle != "1 place" {
		t.Fatalf("Museums says %q", row.Subtitle)
	}
	var shown *toggleswitch.Switch
	for _, o := range row.Suffixes() {
		if sw, ok := o.(*toggleswitch.Switch); ok {
			shown = sw
		}
	}
	test.Tap(shown)
	if !findList(s.lists, s.lists[0].ID).Hidden || len(s.marked) != 1 || s.bookmarks[s.marked[0]].Name != retiro.Name {
		t.Fatalf("hiding Museums left pins of %v", s.marked)
	}
	if row := find[*boxedlist.ActionRow](t, p.bookmarksPage, "Museums"); row.Subtitle != "1 place · hidden" {
		t.Fatalf("hidden Museums says %q", row.Subtitle)
	}
	s.m.MoveTo(museo.Position)
	s.moved()
	if !s.addBookmark.Disabled() {
		t.Fatal("a hidden bookmark could be saved again")
	}

	reopened := newScreen(func(string) {}, &index{}, mapview.New(waiting{}, mapview.Options{Start: madrid}), madrid)
	t.Cleanup(reopened.close)
	newPages(reopened, store.NewMemory(1<<20), settings{}, p.prefs)
	if len(reopened.lists) != 1 || !reopened.lists[0].Hidden || reopened.listOf(reopened.bookmarks[1]).Name != "Museums" {
		t.Fatalf("restored lists %+v, bookmarks %+v", reopened.lists, reopened.bookmarks)
	}
}

func TestUnsortedCanBeHidden(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	test.Tap(s.addBookmark)
	if !p.setHidden("", true) || len(s.marked) != 0 || !findList(s.lists, "").Hidden {
		t.Fatalf("Unsorted still shows pins %v", s.marked)
	}
	if !p.setHidden("", false) || len(s.marked) != 1 {
		t.Fatal("Unsorted could not be shown again")
	}
	if p.setHidden("gone", true) {
		t.Fatal("a missing list was hidden")
	}
}

func TestListPageSearchesAndSorts(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	day := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	saved := []bookmark{
		{Name: "Retiro", Position: mapview.Position{Latitude: retiro.Latitude, Longitude: retiro.Longitude, Zoom: 15}, Saved: day},
		{Name: "Árbol", Position: sol, Note: "spring water", Saved: day.Add(48 * time.Hour)},
		{Name: "Casa de Campo", Position: mapview.Position{Latitude: 40.4192, Longitude: -3.7478, Zoom: 15}, Saved: day.Add(24 * time.Hour)},
	}
	if !p.saveBookmarks(saved) {
		t.Fatal(p.bookmarkProblem)
	}
	s.m.MoveTo(madrid)
	p.openList("", true)
	content := p.top().content
	placesOf := func() []string {
		var names []string
		for _, n := range titles(content) {
			if slices.ContainsFunc(saved, func(b bookmark) bool { return b.Name == n }) {
				names = append(names, n)
			}
		}
		return strings.Fields(strings.Join(names, " | "))
	}
	order := func() string { return strings.Join(placesOf(), " ") }
	sorting := all[*dropdown.DropDown](content)[0]
	for i, want := range map[int]string{
		sortNearest: "Árbol | Retiro | Casa de Campo",
		sortNewest:  "Árbol | Casa de Campo | Retiro",
		sortName:    "Árbol | Casa de Campo | Retiro",
	} {
		sorting.SetSelected(i)
		sorting.OnChanged(i)
		if got := order(); got != strings.Join(strings.Fields(want), " ") {
			t.Errorf("sorted by %s: %q, want %q", sortings[i], got, want)
		}
	}
	if p.prefs.Int(sortKey) != p.sortBy {
		t.Error("the order chosen was not kept")
	}
	all[*entry.Entry](content)[0].SetText("SPRING")
	if got := order(); got != "Árbol" {
		t.Errorf("search for a note found %q", got)
	}
	all[*entry.Entry](content)[0].SetText("arbol")
	if got := order(); got != "Árbol" {
		t.Errorf("search without accents found %q", got)
	}
	all[*entry.Entry](content)[0].SetText("nowhere")
	find[*boxedlist.ActionRow](t, content, "No places match")
}

func TestDeletingAListKeepsItsBookmarksUnsorted(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	if !p.saveLists([]list{{ID: "3", Name: "Water", Color: "blue", Symbol: "water"}}) ||
		!p.saveBookmarks([]bookmark{{Name: "Fuente", Position: sol, List: "3"}}) {
		t.Fatal(p.bookmarkProblem)
	}
	if got := symbolOf(s.bookmarks[0], s.listOf(s.bookmarks[0])); got != "water" {
		t.Fatalf("a bookmark of Water shows %q", got)
	}
	test.Tap(find[*boxedlist.ActionRow](t, p.bookmarksPage, "Water"))
	if p.top().title != "Water" || p.top().subtitle != "1 place" {
		t.Fatalf("list page titled %q, %q", p.top().title, p.top().subtitle)
	}
	test.Tap(find[*boxedlist.ButtonRow](t, p.top().content, "Delete List"))
	if p.top() != nil || len(s.lists) != 0 || s.bookmarks[0].List != "" || s.listOf(s.bookmarks[0]).Name != unsortedName {
		t.Fatalf("after delete: lists %+v, bookmarks %+v", s.lists, s.bookmarks)
	}
	if got := titles(p.bookmarksPage); slices.Contains(got, "Water") || !slices.Contains(got, unsortedName) {
		t.Fatalf("Bookmarks page shows %q", got)
	}
}

func TestNewListsTakeFreeNamesAndColors(t *testing.T) {
	lists := []list{{ID: "1", Name: "New List", Color: "blue"}, {ID: "7", Name: "Fuel", Color: "green"}, {ID: "", Hidden: true}}
	if got := newListID(lists); got != "8" {
		t.Errorf("new ID %q", got)
	}
	if got := freeName(lists); got != "New List 2" {
		t.Errorf("new name %q", got)
	}
	if got := freeColor(lists); got != "yellow" {
		t.Errorf("new color %q", got)
	}
}

func TestTooManyListsAreRefused(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	lists := make([]list, listsKept)
	for i := range lists {
		lists[i] = list{ID: newListID(lists[:i]), Name: "L", Color: "blue"}
	}
	if !p.saveLists(lists) {
		t.Fatal(p.bookmarkProblem)
	}
	p.newList()
	if len(p.screen.lists) != listsKept || p.top() != nil || !strings.Contains(p.bookmarkProblem, "64 lists") {
		t.Fatalf("lists %d, problem %q", len(p.screen.lists), p.bookmarkProblem)
	}
	if p.saveLists(append(lists, list{ID: "x", Name: "One more"}, list{Hidden: true})) {
		t.Fatal("too many lists were saved")
	}
}

func TestEditorKeepsChangesOnTheWayBack(t *testing.T) {
	p, _, w := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	if !p.saveLists([]list{{ID: "1", Name: "Water", Color: "blue", Symbol: "water"}}) ||
		!p.saveBookmarks([]bookmark{{Name: "Fuente", Position: sol, List: "1", Source: "Map", Saved: now()}}) {
		t.Fatal(p.bookmarkProblem)
	}
	p.stack.Select(bookmarksPage)
	p.editBookmark(s.bookmarks[0])
	if w.Header.Title != "Edit Bookmark" || w.Header.Subtitle != "Fuente" {
		t.Fatalf("header %q, %q", w.Header.Title, w.Header.Subtitle)
	}
	content := p.top().content
	find[*boxedlist.ActionRow](t, content, "Saved")
	test.Tap(find[*boxedlist.ActionRow](t, content, "Coordinates").Suffixes()[0].(*button.Button))
	if got := fyne.CurrentApp().Clipboard().Content(); got != "40.41690, -3.70350" {
		t.Errorf("copied %q", got)
	}
	find[*boxedlist.EntryRow](t, content, "Name").Entry.SetText("  ")
	find[*boxedlist.EntryRow](t, content, "Note").Entry.SetText("  cold all year  ")
	p.pop()
	b := s.bookmarks[0]
	if b.Name != "Fuente" || b.Note != "cold all year" || b.Symbol != "" || b.List != "1" {
		t.Fatalf("edited %+v", b)
	}

	p.editBookmark(b)
	content = p.top().content
	find[*boxedlist.EntryRow](t, content, "Name").Entry.SetText("Fuente Fría")
	find[*boxedlist.EntryRow](t, content, "Note").Entry.SetText(strings.Repeat("é", noteLength+5))
	find[*boxedlist.ComboRow](t, content, "List").DropDown.SetSelected(1) // Unsorted
	p.pop()
	b = s.bookmarks[0]
	if b.Name != "Fuente Fría" || len([]rune(b.Note)) != noteLength || b.List != "" || b.Symbol != "" {
		t.Fatalf("edited %+v", b)
	}

	p.editBookmark(b)
	all[*togglegroup.Group](p.top().content)[0].SetActive(3) // fuel
	test.Tap(find[*boxedlist.ActionRow](t, p.top().content, "Show on Map"))
	if p.top() != nil || p.stack.Selected() != mapPage || s.bookmarks[0].Symbol != "fuel" {
		t.Fatalf("Show on Map: page %v, symbol %q", p.top(), s.bookmarks[0].Symbol)
	}
	var stored []bookmark
	if err := json.Unmarshal([]byte(p.prefs.String(bookmarksKey)), &stored); err != nil || stored[0].Symbol != "fuel" {
		t.Fatalf("stored %+v, %v", stored, err)
	}
}

func TestPagesStackOverTheMainView(t *testing.T) {
	p, view, w := opened(t, 420, store.NewMemory(1<<20))
	test.Tap(p.screen.addBookmark)
	main := w.Header.Title
	p.openList("", true)
	list := p.top()
	if w.Header.Title != "All Bookmarks" || w.Header.Subtitle != "1 place" || view.Visible() || !p.back.Visible() || p.menu.Visible() {
		t.Fatalf("list page: header %q %q, view %v", w.Header.Title, w.Header.Subtitle, view.Visible())
	}
	p.editBookmark(p.screen.bookmarks[0])
	if w.Header.Title != "Edit Bookmark" || list.content.Visible() || !p.top().content.Visible() {
		t.Fatal("the editor did not show over the list")
	}
	test.Tap(p.back)
	if p.top() != list || w.Header.Title != "All Bookmarks" || !list.content.Visible() {
		t.Fatal("Back did not return to the list")
	}
	p.showAbout()
	p.popAll()
	if p.top() != nil || !view.Visible() || p.back.Visible() || !p.menu.Visible() || w.Header.Title != main {
		t.Fatalf("back to the view: title %q", w.Header.Title)
	}
	p.pop() // nothing left to close
}

func TestWriteGPX(t *testing.T) {
	ele := 1612.0
	saved := []bookmark{
		{Name: `Fuente "<&>"`, Position: sol, List: "1", Note: "cold", Elevation: &ele, Saved: time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)},
		{Name: "Plain", Position: mapview.Position{Latitude: -0.000001, Longitude: 179.9999999, Zoom: 3}, Symbol: "flag"},
	}
	lists := []list{{ID: "1", Name: "Water", Color: "blue", Symbol: "water"}}
	var out bytes.Buffer
	if err := writeGPX(&out, saved, lists); err != nil {
		t.Fatal(err)
	}
	var doc gpxFile
	if err := xml.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("%v in\n%s", err, out.String())
	}
	want := []gpxWaypoint{
		{Latitude: "40.4169000", Longitude: "-3.7035000", Elevation: "1612.0", Time: "2026-12-02T09:30:00Z", Name: `Fuente "<&>"`, Note: "cold", Symbol: "water", Type: "Water"},
		{Latitude: "-0.0000010", Longitude: "179.9999999", Name: "Plain", Symbol: "flag", Type: unsortedName},
	}
	if doc.Version != "1.1" || doc.XMLName.Space != "http://www.topografix.com/GPX/1/1" || !slices.Equal(doc.Waypoints, want) {
		t.Fatalf("read back %+v", doc)
	}
	if !strings.HasPrefix(out.String(), "<?xml") || strings.Contains(out.String(), "e-") {
		t.Fatalf("written:\n%s", out.String())
	}
}

func TestExportedBookmarksAndFileNames(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	if !p.saveLists([]list{{ID: "1", Name: "Agua / Fuentes", Color: "blue"}}) ||
		!p.saveBookmarks([]bookmark{{Name: "A", Position: sol, List: "1"}, {Name: "B", Position: madrid}}) {
		t.Fatal(p.bookmarkProblem)
	}
	for _, c := range []struct {
		id    string
		all   bool
		names string
		file  string
	}{{"1", false, "A", "Agua - Fuentes.gpx"}, {"", false, "B", "Unsorted.gpx"}, {"", true, "A B", "Bookmarks.gpx"}} {
		chosen, file := p.exported(c.id, c.all)
		var names []string
		for _, b := range chosen {
			names = append(names, b.Name)
		}
		if strings.Join(names, " ") != c.names || file != c.file {
			t.Errorf("export of %q: %q in %q", c.id, names, file)
		}
	}
	for in, want := range map[string]string{"..": "Bookmarks", " ": "Bookmarks", "a\x00b": "a-b", "Peñalara": "Peñalara"} {
		if got := fileName(in); got != want {
			t.Errorf("file name of %q is %q, want %q", in, got, want)
		}
	}
}

func TestSavedOnAndRecent(t *testing.T) {
	now := time.Date(2026, 12, 10, 18, 0, 0, 0, time.Local)
	for when, want := range map[time.Time]string{
		{}:                       "",
		now.Add(-time.Hour):      "today",
		now.Add(-24 * time.Hour): "yesterday",
		time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local): "4 Mar",
		time.Date(2025, 3, 4, 12, 0, 0, 0, time.Local): "4 Mar 2025",
	} {
		if got := savedOn(when, now); got != want {
			t.Errorf("saved %v: %q, want %q", when, got, want)
		}
	}
	saved := []bookmark{{Name: "old1"}, {Name: "new", Saved: now}, {Name: "old2"}, {Name: "newer", Saved: now.Add(time.Hour)}}
	var names []string
	for _, b := range recent(saved, 3) {
		names = append(names, b.Name)
	}
	if strings.Join(names, " ") != "newer new old1" {
		t.Fatalf("recent: %q", names)
	}
	if got := savedFrom(bookmark{Saved: now, Source: "Map"}, now); got != "Today · Map" {
		t.Errorf("saved from %q", got)
	}
}

func TestPlaceSymbols(t *testing.T) {
	for kind, want := range map[string]string{"drinking_water": "water", "camp_site": "camp", "fuel": "fuel",
		"viewpoint": "viewpoint", "alpine_hut": "shelter", "parking": "parking", "museum": ""} {
		if got := placeSymbol(retiroOf(kind)); got != want {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
	for _, s := range symbols {
		if !knownSymbol(s.name) || symbolIcon(s.name) == nil || len(symbolIcon(s.name).Content()) == 0 {
			t.Errorf("symbol %q has no icon", s.name)
		}
	}
	if symbolIcon("nonsense").Name() != symbolIcon("pin").Name() {
		t.Error("an unknown symbol did not fall back to the pin")
	}
}

func retiroOf(kind string) (place oms.Place) {
	place = retiro
	place.Type = kind
	return place
}

func TestInvalidListsAndFieldsLeaveExistingDataAlone(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	if !p.saveLists([]list{{ID: "1", Name: "Water", Color: "blue"}}) {
		t.Fatal(p.bookmarkProblem)
	}
	test.Tap(p.screen.addBookmark)
	lists, saved := slices.Clone(p.screen.lists), slices.Clone(p.screen.bookmarks)
	keptLists, keptBookmarks := p.prefs.String(listsKey), p.prefs.String(bookmarksKey)
	for name, raw := range map[string]string{
		"malformed": `[`,
		"same ID":   `[{"id":"1","name":"A"},{"id":"1","name":"B"}]`,
		"no name":   `[{"id":"2","name":"  "}]`,
		"too large": strings.Repeat(" ", listBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			p.prefs.SetString(listsKey, raw)
			if err := p.loadBookmarks(); err == nil {
				t.Fatal("invalid lists were loaded")
			}
			if !slices.Equal(p.screen.lists, lists) || !slices.Equal(p.screen.bookmarks, saved) {
				t.Fatal("a failed load changed the lists or bookmarks")
			}
		})
	}
	p.prefs.SetString(listsKey, keptLists)
	nan := math.NaN()
	for name, b := range map[string]bookmark{
		"elevation": {Name: "x", Position: sol, Elevation: &nan},
		"note":      {Name: "x", Position: sol, Note: strings.Repeat("a", noteLength+1)},
		"name":      {Name: strings.Repeat("a", labelBytes+1), Position: sol},
	} {
		if p.saveBookmarks([]bookmark{b}) || p.prefs.String(bookmarksKey) != keptBookmarks {
			t.Errorf("a bookmark with an invalid %s was saved", name)
		}
	}
	if p.saveLists([]list{{ID: "9", Name: strings.Repeat("a", labelBytes+1)}}) {
		t.Error("a list with a name too long was saved")
	}
	// Pins of a hidden list are not drawn, so the map can't check them.
	if !p.setHidden("", true) {
		t.Fatal(p.bookmarkProblem)
	}
	if p.saveBookmarks([]bookmark{{Name: "x", Position: mapview.Position{Latitude: 100, Zoom: 3}}}) {
		t.Error("a hidden bookmark with invalid coordinates was saved")
	}
}

func TestBookmarkRowsKeepToOneLine(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	if !p.saveLists([]list{{ID: "1", Name: "Water", Color: "blue", Symbol: "water"}}) ||
		!p.saveBookmarks([]bookmark{{Name: "Fuente", Position: fuente, List: "1", Note: "Cold all summer", Saved: now()}}) {
		t.Fatal(p.bookmarkProblem)
	}
	row := p.bookmarkList.Rows()[0].(*boxedlist.ActionRow)
	if !strings.HasPrefix(row.Subtitle, "Water · today · ") || strings.Contains(row.Subtitle, "Cold") || row.SubtitleLines != 1 {
		t.Fatalf("recently saved: %q in %d lines", row.Subtitle, row.SubtitleLines)
	}
	test.Tap(find[*boxedlist.ActionRow](t, p.bookmarksPage, "Water"))
	row = find[*boxedlist.ActionRow](t, p.top().content, "Fuente")
	if !strings.HasSuffix(row.Subtitle, " · Cold all summer") || row.SubtitleLines != 1 {
		t.Fatalf("in its list: %q in %d lines", row.Subtitle, row.SubtitleLines)
	}
}

func TestPagesOpenedWithATapShowNoFocusRing(t *testing.T) {
	p, _, w := opened(t, 420, store.NewMemory(1<<20))
	if !p.saveLists([]list{{ID: "1", Name: "Water", Color: "blue"}}) {
		t.Fatal(p.bookmarkProblem)
	}
	water := find[*boxedlist.ActionRow](t, p.bookmarksPage, "Water")
	test.Tap(water)
	if w.Canvas().Focused() != p.back || p.back.FocusRingShown() {
		t.Fatal("a list opened with a tap shows the back button's ring")
	}
	p.pop()
	p.stack.Select(bookmarksPage)
	w.Canvas().Focus(water) // the keyboard, as Tab would
	water.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if p.top() == nil || w.Canvas().Focused() != p.back || !p.back.FocusRingShown() {
		t.Fatal("a list opened with the keyboard hides the back button's ring")
	}
}
