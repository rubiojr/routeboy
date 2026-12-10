package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"

	"code.rbel.co/rubiojr/fade/components/boxedlist"
	"code.rbel.co/rubiojr/fade/components/filepicker"
	"code.rbel.co/rubiojr/fade/components/toast"
	"code.rbel.co/rubiojr/fade/icons"
)

// gpxFile is a GPX 1.1 document of waypoints.
type gpxFile struct {
	XMLName   xml.Name      `xml:"gpx"`
	Version   string        `xml:"version,attr"`
	Creator   string        `xml:"creator,attr"`
	Namespace string        `xml:"xmlns,attr"`
	Waypoints []gpxWaypoint `xml:"wpt"`
}

// gpxWaypoint is a bookmark as a GPX waypoint: its list is the type, which
// OsmAnd reads as a group of favorites.
type gpxWaypoint struct {
	Latitude  string `xml:"lat,attr"`
	Longitude string `xml:"lon,attr"`
	Elevation string `xml:"ele,omitempty"`
	Time      string `xml:"time,omitempty"`
	Name      string `xml:"name"`
	Note      string `xml:"desc,omitempty"`
	Symbol    string `xml:"sym,omitempty"`
	Type      string `xml:"type,omitempty"`
}

// writeGPX writes bookmarks as the waypoints of a GPX file.
func writeGPX(w io.Writer, saved []bookmark, lists []list) error {
	doc := gpxFile{Version: "1.1", Creator: "Routeboy", Namespace: "http://www.topografix.com/GPX/1/1"}
	for _, b := range saved {
		l := findList(lists, b.List)
		wpt := gpxWaypoint{
			Latitude:  fmt.Sprintf("%.7f", b.Position.Latitude),
			Longitude: fmt.Sprintf("%.7f", b.Position.Longitude),
			Name:      b.Name, Note: b.Note, Type: l.Name,
			Symbol: symbolOf(b, l),
		}
		if b.Elevation != nil {
			wpt.Elevation = fmt.Sprintf("%.1f", *b.Elevation)
		}
		if !b.Saved.IsZero() {
			wpt.Time = b.Saved.UTC().Format(time.RFC3339)
		}
		doc.Waypoints = append(doc.Waypoints, wpt)
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// exportRow is the row that saves the bookmarks of a list, or all of them,
// as a GPX file.
func (p *pages) exportRow(id string, all bool) boxedlist.Row {
	row := boxedlist.NewActionRow("Export as GPX…", "Waypoints that OsmAnd and other apps open")
	row.AddSuffix(boxedlist.NewIcon(icons.Raw("document-save")))
	row.SetActivatable(func() { p.export(id, all) })
	return row
}

// exported are the bookmarks of a list, or all of them, and a name for
// their file.
func (p *pages) exported(id string, all bool) ([]bookmark, string) {
	s := p.screen
	if all {
		return s.bookmarks, "Bookmarks.gpx"
	}
	var chosen []bookmark
	for _, b := range s.bookmarks {
		if s.listOf(b).ID == id {
			chosen = append(chosen, b)
		}
	}
	return chosen, fileName(findList(s.lists, id).Name) + ".gpx"
}

// fileName keeps a name to what a file name can hold anywhere.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return '-'
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" || strings.Trim(name, ".") == "" {
		return "Bookmarks"
	}
	return short(name, nameLength)
}

// export asks where to save bookmarks as GPX, then writes them there.
func (p *pages) export(id string, all bool) {
	chosen, name := p.exported(id, all)
	d := filepicker.NewSave(func(w fyne.URIWriteCloser, err error) {
		if err == nil && w != nil {
			err = writeGPX(w, chosen, p.screen.lists)
			if closed := w.Close(); err == nil {
				err = closed
			}
		}
		if err != nil {
			p.bookmarkProblem = "The GPX file could not be written: " + err.Error()
			p.listBookmarks()
			return
		}
		if w != nil {
			p.notify(&toast.Toast{Title: "Exported " + strings.ToLower(placesCount(len(chosen)))})
		}
	}, p.w)
	d.SetTitle("Export as GPX")
	d.SetFileName(name)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".gpx"}))
	d.Show()
}
