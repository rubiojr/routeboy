package main

import (
	"testing"

	"code.rbel.co/rubiojr/fade/components/mapview"
	"code.rbel.co/rubiojr/fade/components/mapview/store"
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
	if !s.filtering || !s.filters.Visible() || len(s.filter.Toggles) != 4 || s.filter.Toggles[3].Label != unsortedName {
		t.Fatalf("chips %+v", s.filter.Toggles)
	}
	top := s.filters.Position().Y
	if top <= s.search.Position().Y+s.search.Size().Height {
		t.Fatalf("chips at %v overlap the search box", top)
	}

	s.filter.SetActive(1)
	s.filter.OnChanged(1)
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
	if s.only != nil || s.filter.Active != 0 || len(s.marked) != 2 {
		t.Fatalf("hiding the list chosen left only %v, pins %v", s.only, s.marked)
	}
	s.filter.OnChanged(2) // Unsorted
	if len(s.marked) != 1 || s.bookmarks[s.marked[0]].Name != "Sin lista" {
		t.Fatalf("Unsorted chosen, pins of %v", s.marked)
	}
	s.filter.OnChanged(0)
	if s.only != nil || len(s.marked) != 2 {
		t.Fatal("All did not show every list again")
	}
}
