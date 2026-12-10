package main

import (
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"code.rbel.co/rubiojr/fade/components/togglegroup"
)

// chipName keeps the names of the lists under the search box short.
const chipName = 16

// setFilters offers a choice under the search box between the pins of all
// lists and those of one, when more than one list has pins to show. A choice
// that is gone falls back to all of them.
func (s *screen) setFilters(lists []list) {
	ids, labels := s.filterChoices(lists)
	active := 0
	if s.only != nil {
		active = slices.Index(ids, *s.only) + 1
	}
	if len(ids) < 2 || active == 0 {
		if s.only != nil {
			s.only = nil
			_ = s.markPlaces(s.bookmarks, s.place)
		}
		active = 0
	}
	s.filterIDs = ids
	s.filtering = len(ids) >= 2
	if !s.filtering {
		s.filters.Objects = nil
		s.filters.Hide()
		s.relayout()
		return
	}
	s.filter = togglegroup.New(labels, s.choose)
	s.filter.SetActive(active)
	s.filters.Objects = []fyne.CanvasObject{container.NewHScroll(s.filter)}
	s.filters.Refresh()
	s.relayout()
}

// filterChoices are the lists that can be shown alone, by ID, and the labels
// of the choice: All, then those lists that show and have pins, then
// Unsorted when other lists are offered.
func (s *screen) filterChoices(lists []list) (ids, labels []string) {
	counts := s.counted()
	labels = []string{"All"}
	for _, l := range lists {
		if l.ID != "" && !l.Hidden && counts[l.ID] > 0 {
			ids, labels = append(ids, l.ID), append(labels, short(l.Name, chipName))
		}
	}
	if !findList(lists, "").Hidden && counts[""] > 0 && len(ids) > 0 {
		ids, labels = append(ids, ""), append(labels, unsortedName)
	}
	return ids, labels
}

// choose shows the pins of all lists, with 0, or of the list chosen.
func (s *screen) choose(chip int) {
	s.only = nil
	if chip > 0 && chip <= len(s.filterIDs) {
		id := s.filterIDs[chip-1]
		s.only = &id
	}
	_ = s.markPlaces(s.bookmarks, s.place)
}
