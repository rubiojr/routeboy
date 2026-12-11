package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"

	"code.rbel.co/rubiojr/fade/components/mapview"
	"code.rbel.co/rubiojr/fade/components/mapview/engine"
	"code.rbel.co/rubiojr/fade/components/mapview/oms"
	"code.rbel.co/rubiojr/fade/components/toast"
	"code.rbel.co/rubiojr/fade/icons"
	"code.rbel.co/rubiojr/fade/style"

	"github.com/rubiojr/routeboy/gpxtrack"
)

const (
	bookmarksKey = "bookmarks"
	listsKey     = "bookmarks.lists"
	sortKey      = "bookmarks.sort"
	// Leave one marker for the current search result and one for the point
	// of a track's elevation profile.
	bookmarksKept = 998
	bookmarkBytes = 1 << 20
	// listsKept and listBytes bound the saved lists.
	listsKept = 64
	listBytes = 64 << 10
	// labelBytes is the longest name a marker can show; noteLength bounds a
	// note.
	labelBytes = 4096
	noteLength = 1000
)

// bookmark is a place saved with the position and zoom it was seen at.
type bookmark struct {
	Name     string           `json:"name"`
	Position mapview.Position `json:"position"`
	// List is the ID of the bookmark's list; none is Unsorted.
	List string `json:"list,omitempty"`
	// Symbol names the picture on its pin; none takes its list's.
	Symbol string `json:"symbol,omitempty"`
	Note   string `json:"note,omitempty"`
	// Elevation is in meters, when it is known.
	Elevation *float64 `json:"elevation,omitempty"`
	// Saved is when the bookmark was made, and Source how.
	Saved  time.Time `json:"saved,omitzero"`
	Source string    `json:"source,omitempty"`
}

// list groups bookmarks under a name, a color and a symbol. The pins of a
// hidden list are left off the map. The list with no ID is Unsorted.
type list struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Symbol string `json:"symbol,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// unsortedName names the list of bookmarks in no other.
const unsortedName = "Unsorted"

// slate is the color of Unsorted.
var slate = color.NRGBA{R: 0x6f, G: 0x83, B: 0x96, A: 0xff}

// listColors are the colors a list can have, in the order they are offered.
var listColors = []struct {
	name  string
	color color.NRGBA
}{
	{"blue", style.Blue4}, {"green", style.Green5}, {"yellow", style.Yellow5}, {"orange", style.Orange5},
	{"red", style.Red4}, {"purple", style.Purple4}, {"brown", style.Brown3}, {"slate", slate},
}

// colorOf is the color a list's color name stands for, slate if unknown.
func colorOf(name string) color.NRGBA {
	for _, c := range listColors {
		if c.name == name {
			return c.color
		}
	}
	return slate
}

// symbols are the pictures a pin can show, in the order they are offered,
// with what each is called.
var symbols = []struct{ name, label string }{
	{"pin", "Pin"}, {"water", "Water"}, {"camp", "Camp"}, {"fuel", "Fuel"},
	{"viewpoint", "Viewpoint"}, {"shelter", "Shelter"}, {"parking", "Parking"}, {"flag", "Flag"},
}

//go:embed icons/move-symbolic.svg
var moveIcon []byte

// moveResource is the icon of moving a pin.
var moveResource = &fyne.StaticResource{StaticName: "move-symbolic.svg", StaticContent: moveIcon}

//go:embed icons/symbol-*-symbolic.svg
var symbolFiles embed.FS

// symbolIcon is a symbol's icon, the pin's if the symbol is unknown.
func symbolIcon(name string) fyne.Resource {
	switch name {
	case "pin", "":
		return icons.Raw("mark-location")
	case "shelter":
		return icons.Raw("user-home")
	}
	file := "icons/symbol-" + name + "-symbolic.svg"
	content, err := symbolFiles.ReadFile(file)
	if err != nil {
		return icons.Raw("mark-location")
	}
	return &fyne.StaticResource{StaticName: "symbol-" + name + "-symbolic.svg", StaticContent: content}
}

// knownSymbol reports whether a symbol can be drawn.
func knownSymbol(name string) bool {
	return slices.ContainsFunc(symbols, func(s struct{ name, label string }) bool { return s.name == name })
}

func sameLocation(a, b mapview.Position) bool {
	return math.Abs(a.Latitude-b.Latitude) < 1e-7 && math.Abs(math.Remainder(a.Longitude-b.Longitude, 360)) < 1e-7
}

// listOf is the list a bookmark belongs to: Unsorted if its list is gone.
func (s *screen) listOf(b bookmark) list {
	return findList(s.lists, b.List)
}

// findList is the list with an ID among lists, or Unsorted when there is
// none: an entry with no ID keeps whether Unsorted is shown.
func findList(lists []list, id string) list {
	unsorted := list{Name: unsortedName, Color: "slate", Symbol: "pin"}
	for _, l := range lists {
		switch l.ID {
		case "":
			unsorted.Hidden = l.Hidden
		case id:
			return l
		}
	}
	return unsorted
}

// symbolOf is the symbol a bookmark's pin shows: its own, else its list's.
func symbolOf(b bookmark, l list) string {
	if b.Symbol != "" {
		return b.Symbol
	}
	return l.Symbol
}

// updateBookmarkButton fills the star while the center is saved, when there
// is nothing to add.
func (s *screen) updateBookmarkButton() {
	icon := "star-new"
	enabled := !s.closed && s.addBookmark.OnTapped != nil && len(s.bookmarks) < bookmarksKept
	for _, saved := range s.bookmarks {
		if sameLocation(saved.Position, s.m.Center()) {
			icon, enabled = "starred", false
			break
		}
	}
	if s.addBookmark.Icon == nil || s.addBookmark.Icon.Name() != icon+"-symbolic.svg" {
		s.addBookmark.SetIcon(icons.Raw(icon))
	}
	if enabled && s.addBookmark.Disabled() {
		s.addBookmark.Enable()
	} else if !enabled && !s.addBookmark.Disabled() {
		s.addBookmark.Disable()
	}
}

// markPlaces keeps saved markers on the map while search results change.
func (s *screen) markPlaces(saved []bookmark, selected *oms.Place) error {
	return s.mark(saved, s.lists, selected)
}

// mark draws the pins of the bookmarks in lists that are shown, then the
// place selected and the point of a track, and remembers which bookmark each
// pin is.
func (s *screen) mark(saved []bookmark, lists []list, selected *oms.Place) error {
	markers, marked := pins(saved, lists, s.only)
	if s.moving != nil {
		for k := len(marked) - 1; k >= 0; k-- {
			if sameLocation(saved[marked[k]].Position, *s.moving) {
				markers, marked = slices.Delete(markers, k, k+1), slices.Delete(marked, k, k+1)
			}
		}
	}
	placeMarker := -1
	if selected != nil {
		at := mapview.Position{Latitude: selected.Latitude, Longitude: selected.Longitude}
		if !slices.ContainsFunc(marked, func(i int) bool { return sameLocation(saved[i].Position, at) }) {
			placeMarker = len(markers)
			markers = append(markers, mapview.Marker{Latitude: at.Latitude, Longitude: at.Longitude, Label: selected.Name})
		}
	}
	if s.cursor != nil {
		markers = append(markers, *s.cursor)
	}
	if err := s.m.SetMarkers(markers...); err != nil {
		return err
	}
	s.marked, s.placeMarker = marked, placeMarker
	return nil
}

// pins are the markers of the bookmarks in lists that are shown, each in its
// list's color with its symbol, with the index of the bookmark each stands
// for. only, when set, is the one list shown.
func pins(saved []bookmark, lists []list, only *string) (markers []mapview.Marker, marked []int) {
	for i, b := range saved {
		l := findList(lists, b.List)
		if l.Hidden || (only != nil && *only != l.ID) {
			continue
		}
		marker := mapview.Marker{Latitude: b.Position.Latitude, Longitude: b.Position.Longitude,
			Label: b.Name, Color: colorOf(l.Color), Shape: mapview.Pin}
		if symbol := symbolOf(b, l); symbol != "pin" && knownSymbol(symbol) {
			marker.Icon = symbolIcon(symbol)
		}
		markers = append(markers, marker)
		marked = append(marked, i)
	}
	return markers, marked
}

// setCursor marks a point of a track, or clears the mark with nil.
func (s *screen) setCursor(at *mapview.Marker) {
	s.cursor = at
	if err := s.markPlaces(s.bookmarks, s.place); err != nil {
		s.cursor = nil
	}
}

// pinned is the bookmark a marker of the map stands for, if any.
func (s *screen) pinned(marker int) (bookmark, bool) {
	if marker < 0 || marker >= len(s.marked) {
		return bookmark{}, false
	}
	return s.bookmarks[s.marked[marker]], true
}

// checkBookmarks says what is wrong with bookmarks that can't be kept.
func checkBookmarks(saved []bookmark) error {
	if len(saved) > bookmarksKept {
		return fmt.Errorf("at most %d bookmarks can be saved", bookmarksKept)
	}
	for _, b := range saved {
		if err := checkBookmark(b); err != nil {
			return err
		}
	}
	return nil
}

// checkBookmark says what is wrong with a bookmark that can't be kept.
func checkBookmark(b bookmark) error {
	p := b.Position
	switch {
	case math.IsNaN(p.Zoom) || p.Zoom < engine.MinZoom || p.Zoom > engine.MaxZoom:
		return errors.New("a bookmark has an invalid zoom")
	case !(math.Abs(p.Latitude) <= 90) || !(math.Abs(p.Longitude) <= 180):
		return errors.New("a bookmark has invalid coordinates")
	case len(b.Name) > labelBytes || utf8.RuneCountInString(b.Note) > noteLength:
		return errors.New("a bookmark has a name or a note too long")
	case b.Elevation != nil && (math.IsNaN(*b.Elevation) || math.IsInf(*b.Elevation, 0)):
		return errors.New("a bookmark has an invalid elevation")
	}
	return nil
}

// checkLists says what is wrong with lists that can't be kept.
func checkLists(lists []list) error {
	if len(lists) > listsKept+1 {
		return fmt.Errorf("at most %d lists can be saved", listsKept)
	}
	ids := make(map[string]bool, len(lists))
	for _, l := range lists {
		if ids[l.ID] {
			return errors.New("two lists have the same ID")
		}
		ids[l.ID] = true
		if l.ID != "" && strings.TrimSpace(l.Name) == "" {
			return errors.New("a list has no name")
		}
		if len(l.Name) > labelBytes {
			return errors.New("a list has a name too long")
		}
	}
	return nil
}

func (s *screen) setBookmarks(saved []bookmark) error {
	if err := checkBookmarks(saved); err != nil {
		return err
	}
	if err := s.mark(saved, s.lists, s.place); err != nil {
		return err
	}
	s.bookmarks = slices.Clone(saved)
	s.updateBookmarkButton()
	return nil
}

func (s *screen) setLists(lists []list) error {
	if err := checkLists(lists); err != nil {
		return err
	}
	if err := s.mark(s.bookmarks, lists, s.place); err != nil {
		return err
	}
	s.lists = slices.Clone(lists)
	return nil
}

// now is the time a bookmark is saved at, to the second so that it reads
// back the same.
var now = func() time.Time { return time.Now().UTC().Truncate(time.Second) }

func (p *pages) addBookmark() {
	s := p.screen
	if s.closed || s.addBookmark.Disabled() {
		return
	}
	at := s.m.Center()
	name := fmt.Sprintf("%.5f, %.5f", at.Latitude, at.Longitude)
	b := bookmark{Name: name, Position: at, Saved: now(), Source: "Map"}
	if s.place != nil && sameLocation(at, mapview.Position{Latitude: s.place.Latitude, Longitude: s.place.Longitude}) {
		b = placeBookmark(*s.place, at)
	}
	p.keep(b)
}

// keepPoint saves a point of a track's profile as a bookmark, named after
// the track and how far along it the point lies.
func (p *pages) keepPoint(t *track, at gpxtrack.Sample) bool {
	elevation := at.Elevation
	zoom := min(max(p.screen.m.Center().Zoom, 15), engine.MaxZoom)
	name := short(t.name, rowName)
	return p.keep(bookmark{Name: fmt.Sprintf("%s · km %.1f", name, at.Distance/1000),
		Position:  mapview.Position{Latitude: at.Latitude, Longitude: at.Longitude, Zoom: zoom},
		Elevation: &elevation, Saved: now(), Source: "Track · " + name})
}

// placeBookmark is a bookmark of a place found by a search, with the symbol
// its type suggests.
func placeBookmark(place oms.Place, at mapview.Position) bookmark {
	source := "Search"
	if place.Type != "" {
		source += " · " + strings.ReplaceAll(place.Type, "_", " ")
	}
	return bookmark{Name: short(place.Name, nameLength), Position: at, Symbol: placeSymbol(place),
		Saved: now(), Source: source}
}

// placeSymbol is the symbol that suits a place's type, or none.
func placeSymbol(place oms.Place) string {
	switch place.Type {
	case "drinking_water", "water_point", "spring", "fountain", "watering_place":
		return "water"
	case "camp_site", "camp_pitch", "caravan_site":
		return "camp"
	case "fuel", "charging_station":
		return "fuel"
	case "viewpoint", "peak", "saddle":
		return "viewpoint"
	case "shelter", "alpine_hut", "wilderness_hut", "hostel", "hotel", "guest_house":
		return "shelter"
	case "parking", "motorcycle_parking":
		return "parking"
	}
	return ""
}

// keep saves a new bookmark first, unless one is already there.
func (p *pages) keep(b bookmark) bool {
	for _, saved := range p.screen.bookmarks {
		if sameLocation(saved.Position, b.Position) {
			return false
		}
	}
	if !p.saveBookmarks(append([]bookmark{b}, p.screen.bookmarks...)) {
		return false
	}
	if b.Elevation == nil {
		p.fillElevation(b.Position)
	}
	return true
}

// fillElevation asks for the elevation of the bookmark at a position,
// which has none, and keeps it once it comes, unless the bookmark went or
// got one meanwhile.
func (p *pages) fillElevation(at mapview.Position) {
	s := p.screen
	s.elevationOf(at.Latitude, at.Longitude, func(meters float64) {
		i := slices.IndexFunc(s.bookmarks, func(b bookmark) bool { return sameLocation(b.Position, at) })
		if i < 0 || s.bookmarks[i].Elevation != nil {
			return
		}
		b := s.bookmarks[i]
		b.Elevation = &meters
		ps := p.placeSheet
		if p.replaceBookmark(at, b) && ps.showing && ps.saved != nil && sameLocation(ps.saved.Position, at) {
			ps.showBookmark(b)
		}
	})
}

func (p *pages) showBookmark(b bookmark) {
	p.popAll()
	p.stack.Select(mapPage)
	p.screen.visitAt(oms.Place{Name: b.Name, Latitude: b.Position.Latitude, Longitude: b.Position.Longitude}, b.Position)
}

func (p *pages) removeBookmark(b bookmark) bool {
	saved := slices.DeleteFunc(slices.Clone(p.screen.bookmarks), func(other bookmark) bool {
		return sameLocation(other.Position, b.Position)
	})
	selected := p.screen.place
	if selected != nil && sameLocation(b.Position, mapview.Position{Latitude: selected.Latitude, Longitude: selected.Longitude}) {
		p.screen.place = nil
	}
	ok := p.saveBookmarks(saved)
	if !ok {
		p.screen.place = selected
	}
	p.screen.moved()
	return ok
}

// removeWithUndo removes a bookmark at once, and offers to put it back
// where it was.
func (p *pages) removeWithUndo(b bookmark) {
	s := p.screen
	i := slices.IndexFunc(s.bookmarks, func(other bookmark) bool { return sameLocation(other.Position, b.Position) })
	if i < 0 {
		return
	}
	removed := s.bookmarks[i]
	if !p.removeBookmark(removed) {
		return
	}
	p.notify(&toast.Toast{Title: "Removed " + short(removed.Name, nameLength), Button: "Undo",
		OnButton: func() { p.restore(removed, i) }})
}

// restore puts a bookmark removed back where it was, unless another took its
// place on the map meanwhile.
func (p *pages) restore(b bookmark, at int) {
	saved := slices.Clone(p.screen.bookmarks)
	if slices.ContainsFunc(saved, func(other bookmark) bool { return sameLocation(other.Position, b.Position) }) {
		return
	}
	p.saveBookmarks(slices.Insert(saved, min(at, len(saved)), b))
}

// notify shows a toast over the window, once it has one, above the bars at
// its bottom.
func (p *pages) notify(t *toast.Toast) {
	if p.toasts != nil {
		p.toasts.SetBottom(p.clearBottom())
		p.toasts.AddToast(t)
	}
}

// clearBottom is how much of the bottom of the window toasts keep clear: on
// the main view, the bar of pages and, over the map, the sheet open or its
// bar.
func (p *pages) clearBottom() float32 {
	if p.top() != nil || p.view == nil {
		return 0
	}
	bottom := p.view.Size().Height - p.stack.Size().Height
	if p.stack.Selected() == mapPage {
		switch sheet := p.details.sheet; {
		case sheet.IsOpen():
			bottom += sheet.SheetHeight()
		case sheet.RevealBottomBar():
			bottom += sheet.BottomBarHeight()
		}
	}
	return max(0, bottom)
}

// movePin lets the map put the bookmark at a position somewhere else: the
// map goes to it, its pin leaves the map, and the crosshair marks where it
// goes. An editor open saves what changed first.
func (p *pages) movePin(at mapview.Position) {
	p.closeSheet()
	p.popAll()
	s := p.screen
	i := slices.IndexFunc(s.bookmarks, func(b bookmark) bool { return sameLocation(b.Position, at) })
	if i < 0 {
		return
	}
	b := s.bookmarks[i]
	where := b.Position
	p.stack.Select(mapPage)
	s.place, s.moving = nil, &where
	s.m.MoveTo(where)
	_ = s.markPlaces(s.bookmarks, nil)
	s.moved()
	p.placeSheet.startMove(b)
}

// replaceBookmark puts changed in the place of the bookmark at was.
func (p *pages) replaceBookmark(was mapview.Position, changed bookmark) bool {
	saved := slices.Clone(p.screen.bookmarks)
	i := slices.IndexFunc(saved, func(b bookmark) bool { return sameLocation(b.Position, was) })
	if i < 0 {
		return false
	}
	saved[i] = changed
	return p.saveBookmarks(saved)
}

func (p *pages) loadBookmarks() error {
	raw := p.prefs.StringWithFallback(listsKey, "[]")
	if len(raw) > listBytes {
		return errors.New("saved lists exceed 64 KiB")
	}
	var lists []list
	if err := json.Unmarshal([]byte(raw), &lists); err != nil {
		return fmt.Errorf("read saved lists: %w", err)
	}
	raw = p.prefs.StringWithFallback(bookmarksKey, "[]")
	if len(raw) > bookmarkBytes {
		return errors.New("saved bookmarks exceed 1 MiB")
	}
	var saved []bookmark
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return fmt.Errorf("read saved bookmarks: %w", err)
	}
	if err := checkLists(lists); err != nil {
		return err
	}
	if err := checkBookmarks(saved); err != nil {
		return err
	}
	s := p.screen
	if err := s.mark(saved, lists, s.place); err != nil {
		return err
	}
	s.lists, s.bookmarks = lists, saved
	s.updateBookmarkButton()
	return nil
}

func (p *pages) saveBookmarks(saved []bookmark) bool {
	data, err := json.Marshal(saved)
	if err == nil && len(data) > bookmarkBytes {
		err = errors.New("saved bookmarks exceed 1 MiB")
	}
	if err == nil {
		err = p.screen.setBookmarks(saved)
	}
	return p.stored(bookmarksKey, data, err)
}

func (p *pages) saveLists(lists []list) bool {
	data, err := json.Marshal(lists)
	if err == nil && len(data) > listBytes {
		err = errors.New("saved lists exceed 64 KiB")
	}
	if err == nil {
		err = p.screen.setLists(lists)
	}
	return p.stored(listsKey, data, err)
}

// stored keeps data under a key unless err says it could not be kept, then
// shows the bookmarks as they are now.
func (p *pages) stored(key string, data []byte, err error) bool {
	if err != nil {
		p.bookmarkProblem = err.Error()
		p.popAll()
		p.stack.Select(bookmarksPage)
	} else {
		p.prefs.SetString(key, string(data))
		p.bookmarkProblem = ""
	}
	p.listBookmarks()
	return err == nil
}

// newListID is an ID no list has.
func newListID(lists []list) string {
	most := 0
	for _, l := range lists {
		if n, err := strconv.Atoi(l.ID); err == nil && n > most {
			most = n
		}
	}
	return strconv.Itoa(most + 1)
}

// setHidden shows a list's pins on the map, or leaves them off.
func (p *pages) setHidden(id string, hidden bool) bool {
	lists := slices.Clone(p.screen.lists)
	i := slices.IndexFunc(lists, func(l list) bool { return l.ID == id })
	switch {
	case i >= 0:
		lists[i].Hidden = hidden
	case id == "":
		lists = append(lists, list{Name: unsortedName, Color: "slate", Hidden: hidden})
	default:
		return false
	}
	return p.saveLists(lists)
}

// counted is how many bookmarks each list has, by list ID; those of lists
// that are gone count as Unsorted.
func (s *screen) counted() map[string]int {
	counts := make(map[string]int)
	for _, b := range s.bookmarks {
		counts[s.listOf(b).ID]++
	}
	return counts
}

// between is the distance in meters between two positions.
func between(a, b mapview.Position) float64 {
	const earth = 6371008.8
	φ1, φ2 := a.Latitude*math.Pi/180, b.Latitude*math.Pi/180
	dφ, dλ := φ2-φ1, math.Remainder(b.Longitude-a.Longitude, 360)*math.Pi/180
	h := math.Pow(math.Sin(dφ/2), 2) + math.Cos(φ1)*math.Cos(φ2)*math.Pow(math.Sin(dλ/2), 2)
	return 2 * earth * math.Asin(math.Sqrt(min(1, h)))
}
