package main

import (
	"slices"

	"fyne.io/fyne/v2"
)

// chipName keeps the names of the lists under the search box short.
const chipName = 16

// setFilters offers a choice under the search box between the pins of all
// lists and those of one, when more than one list has pins to show. A choice
// that is gone falls back to all of them.
func (s *screen) setFilters(lists []list) {
	choices := s.filterChoices(lists)
	active := 0
	if s.only != nil {
		active = slices.IndexFunc(choices, func(l list) bool { return l.ID == *s.only }) + 1
	}
	if len(choices) < 2 || active == 0 {
		if s.only != nil {
			s.only = nil
			_ = s.markPlaces(s.bookmarks, s.place)
		}
		active = 0
	}
	s.filterIDs = s.filterIDs[:0]
	s.filtering = len(choices) >= 2
	if !s.filtering {
		s.chips = nil
		s.filters.Objects = nil
		s.filters.Hide()
		s.relayout()
		return
	}
	counts, shown := s.counted(), 0
	for _, b := range s.bookmarks {
		if !findList(lists, b.List).Hidden {
			shown++
		}
	}
	s.chips = []*chip{newChip("All", shown, nil, func() { s.choose(0) })}
	for i, l := range choices {
		s.filterIDs = append(s.filterIDs, l.ID)
		s.chips = append(s.chips, newChip(short(l.Name, chipName), counts[l.ID], colorOf(l.Color), func() { s.choose(i + 1) }))
	}
	chooseChip(s.chips, active)
	s.filters.Objects = []fyne.CanvasObject{chipRow(s.chips, active)}
	s.filters.Refresh()
	s.relayout()
}

// filterChoices are the lists that can be shown alone: those that show and
// have pins, then Unsorted when other lists are offered.
func (s *screen) filterChoices(lists []list) []list {
	counts := s.counted()
	var choices []list
	for _, l := range lists {
		if l.ID != "" && !l.Hidden && counts[l.ID] > 0 {
			choices = append(choices, l)
		}
	}
	if unsorted := findList(lists, ""); !unsorted.Hidden && counts[""] > 0 && len(choices) > 0 {
		choices = append(choices, unsorted)
	}
	return choices
}

// choose shows the pins of all lists, with 0, or of the list of that chip.
func (s *screen) choose(i int) {
	s.only = nil
	if i > 0 && i <= len(s.filterIDs) {
		id := s.filterIDs[i-1]
		s.only = &id
	}
	chooseChip(s.chips, i)
	_ = s.markPlaces(s.bookmarks, s.place)
}
