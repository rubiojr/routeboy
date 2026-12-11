package main

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"code.rbel.co/rubiojr/fade/components/base"
	"code.rbel.co/rubiojr/fade/components/mapview"
	"code.rbel.co/rubiojr/fade/components/mapview/store"
	"code.rbel.co/rubiojr/fade/style"
)

func TestChipsChooseWhichListTheMapShows(t *testing.T) {
	p, _, _ := opened(t, 420, store.NewMemory(1<<20))
	s := p.screen
	if !p.saveLists([]list{{ID: "1", Name: "Water", Color: "blue"}, {ID: "2", Name: "Fuel", Color: "orange"}}) ||
		!p.saveBookmarks([]bookmark{{Name: "Fuente", Position: sol, List: "1"}}) {
		t.Fatal(p.bookmarkProblem)
	}
	if s.filtering || s.filters.Visible() {
		t.Fatal("one list with pins offered a choice")
	}
	if !p.saveBookmarks(append(s.bookmarks,
		bookmark{Name: "Gasolinera", Position: madrid, List: "2"},
		bookmark{Name: "Sin lista", Position: mapview.Position{Latitude: 40.43, Longitude: -3.7, Zoom: 14}})) {
		t.Fatal(p.bookmarkProblem)
	}
	if !s.filtering || !s.filters.Visible() || len(s.chips) != 4 {
		t.Fatalf("%d chips", len(s.chips))
	}
	for i, want := range []struct {
		name  string
		count int
		dot   color.Color
	}{{"All", 3, nil}, {"Water", 1, colorOf("blue")}, {"Fuel", 1, colorOf("orange")}, {unsortedName, 1, colorOf("slate")}} {
		if c := s.chips[i]; c.name != want.name || c.count != want.count || c.dot != want.dot || c.chosen != (i == 0) {
			t.Fatalf("chip %d: %q %d %v chosen %v", i, c.name, c.count, c.dot, c.chosen)
		}
	}
	top := s.filters.Position().Y
	if top <= s.search.Position().Y+s.search.Size().Height {
		t.Fatalf("chips at %v overlap the search box", top)
	}

	test.Tap(s.chips[1])
	if !s.chips[1].chosen || s.chips[0].chosen {
		t.Fatal("tapping Water did not choose it")
	}
	if len(s.marked) != 1 || s.bookmarks[s.marked[0]].Name != "Fuente" {
		t.Fatalf("Water chosen, pins of %v", s.marked)
	}
	s.show(nil, nil)
	if s.filters.Visible() {
		t.Fatal("chips show under the search results")
	}
	s.clear()
	if !s.filters.Visible() {
		t.Fatal("chips did not come back after the results")
	}

	if !p.setHidden("1", true) {
		t.Fatal(p.bookmarkProblem)
	}
	if s.only != nil || !s.chips[0].chosen || len(s.chips) != 3 || s.chips[0].count != 2 || len(s.marked) != 2 {
		t.Fatalf("hiding the list chosen left only %v, pins %v", s.only, s.marked)
	}
	test.Tap(s.chips[2]) // Unsorted
	if len(s.marked) != 1 || s.bookmarks[s.marked[0]].Name != "Sin lista" {
		t.Fatalf("Unsorted chosen, pins of %v", s.marked)
	}
	test.Tap(s.chips[0])
	if s.only != nil || len(s.marked) != 2 {
		t.Fatal("All did not show every list again")
	}
}

func TestChipShowsItsListAndWhetherItIsChosen(t *testing.T) {
	test.NewTempApp(t).Settings().SetTheme(style.NewTheme())
	tapped := 0
	c := newChip("Water", 9, colorOf("blue"), func() { tapped++ })
	r := test.TempWidgetRenderer(t, c).(*chipRenderer)
	if r.name.Text != "Water" || r.count.Text != "9" || !r.dot.Visible() || r.ground.StrokeWidth != 0 {
		t.Fatalf("chip shows %q %q, dot %v, border %v", r.name.Text, r.count.Text, r.dot.Visible(), r.ground.StrokeWidth)
	}
	plain, width := r.ground.FillColor, r.MinSize().Width
	c.setChosen(true)
	if r.ground.StrokeWidth == 0 || r.ground.FillColor == plain {
		t.Fatal("a chosen chip looks like the others")
	}

	all := newChip("All", -1, nil, nil)
	ar := test.TempWidgetRenderer(t, all).(*chipRenderer)
	if ar.count.Text != "" || ar.dot.Visible() || ar.MinSize().Width >= width || ar.MinSize().Height != chipHeight {
		t.Fatalf("a chip without a count or dot: %q, dot %v, %v", ar.count.Text, ar.dot.Visible(), ar.MinSize())
	}

	c.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	c.TypedRune(' ')
	if tapped != 2 {
		t.Fatalf("the keyboard chose it %d times, want 2", tapped)
	}
	c.MouseDown(&desktop.MouseEvent{})
	c.FocusGained()
	c.MouseUp(&desktop.MouseEvent{})
	if r.ring.Object().Visible() {
		t.Fatal("a click showed the focus ring")
	}
	c.FocusLost()
	c.FocusGained()
	if !r.ring.Object().Visible() || !c.FocusRingShown() {
		t.Fatal("keyboard focus did not show the ring")
	}

	// Focus given from code after a tap stays quiet until a key.
	quiet := newChip("Fuel", 1, nil, nil)
	qr := test.TempWidgetRenderer(t, quiet).(*chipRenderer)
	canvas := test.NewTempWindow(t, quiet).Canvas()
	base.Focus(canvas, quiet)
	if canvas.Focused() != quiet || qr.ring.Object().Visible() || quiet.FocusRingShown() {
		t.Fatal("focus from code with no keyboard in use showed the ring")
	}
	quiet.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	if !qr.ring.Object().Visible() {
		t.Fatal("a key typed did not show the ring")
	}
}

func TestChipRowsScrollWithoutABar(t *testing.T) {
	test.NewTempApp(t).Settings().SetTheme(style.NewTheme())
	row := chipRow([]*chip{newChip("All", 1, nil, nil)}, 0)
	th := row.(*fyne.Container).Objects[0].(*container.ThemeOverride).Theme
	if th.Size(theme.SizeNameScrollBar) != 0 || th.Size(theme.SizeNameScrollBarSmall) != 0 {
		t.Fatal("the chips scroll with a bar")
	}
	if th.Size(theme.SizeNameText) != style.NewTheme().Size(theme.SizeNameText) ||
		th.Color(style.ColorNameAccentBG, style.Variant()) != style.NewTheme().Color(style.ColorNameAccentBG, style.Variant()) {
		t.Fatal("the chips lost the application's theme")
	}
}

func TestChipRowsShowTheChosenChip(t *testing.T) {
	test.NewTempApp(t).Settings().SetTheme(style.NewTheme())
	var chips []*chip
	for _, name := range []string{"Water", "Camps", "Fuel", "Viewpoints", "Unsorted"} {
		chips = append(chips, newChip(name, -1, colorOf("blue"), nil))
	}
	row := chipRow(chips, 4)
	row.Resize(fyne.NewSize(200, row.MinSize().Height))
	scroll := row.(*fyne.Container).Objects[0].(*container.ThemeOverride).Content.(*container.Scroll)
	last := chips[4]
	if x := last.Position().X - scroll.Offset.X; x < 0 || x+last.Size().Width > 200 {
		t.Fatalf("the chosen chip lies at %v of a row 200 wide, scrolled %v", x, scroll.Offset.X)
	}
	scroll.Offset.X = 0
	row.Resize(fyne.NewSize(201, row.MinSize().Height))
	if scroll.Offset.X != 0 {
		t.Fatal("the row scrolled back to the chip after the first time")
	}

	first := chipRow(chips, 0)
	first.Resize(fyne.NewSize(200, first.MinSize().Height))
	if first.(*fyne.Container).Objects[0].(*container.ThemeOverride).Content.(*container.Scroll).Offset.X != 0 {
		t.Fatal("a row scrolled to a chip that shows")
	}

	// Laid out narrow first, as a row is before it gets its width.
	narrow := chipRow(chips, 3)
	narrow.Resize(fyne.NewSize(40, narrow.MinSize().Height))
	narrow.Resize(fyne.NewSize(380, narrow.MinSize().Height))
	scroll = narrow.(*fyne.Container).Objects[0].(*container.ThemeOverride).Content.(*container.Scroll)
	chosen := chips[3]
	if x := chosen.Position().X - scroll.Offset.X; x < 0 || x+chosen.Size().Width > 380 || scroll.Offset.X > chosen.Position().X {
		t.Fatalf("after a narrow layout the chosen chip lies at %v, scrolled %v", x, scroll.Offset.X)
	}
	wide := chipRow(chips, 0)
	wide.Resize(fyne.NewSize(40, wide.MinSize().Height))
	wide.Resize(fyne.NewSize(380, wide.MinSize().Height))
	if wide.(*fyne.Container).Objects[0].(*container.ThemeOverride).Content.(*container.Scroll).Offset.X != 0 {
		t.Fatal("the first chip chosen left the row scrolled after a narrow layout")
	}
}
