package main

import (
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"code.rbel.co/rubiojr/fade/components/base"
	"code.rbel.co/rubiojr/fade/style"
)

// A chip is chipHeight tall, its words chipPadding in from each side and
// chipSpace from its dot and count. Chips in a row are chipGap apart, with
// chipShade around the row for their shadows.
const (
	chipHeight  float32 = 34
	chipPadding float32 = 12
	chipSpace   float32 = 6
	chipDot     float32 = 10
	chipGap     float32 = 8
	chipShade   float32 = 4
	// chipChosen is how much of the accent tints a chosen chip.
	chipChosen float32 = 0.18
)

// chip is a pill that picks a list: a dot in the list's color, its name and
// how many places it has. It floats over the map like the search box. Of a
// row of chips, one is chosen.
type chip struct {
	widget.BaseWidget
	name string
	// count, unless negative, is how many places the list has.
	count int
	// dot is the list's color, nil for no dot.
	dot      color.Color
	chosen   bool
	OnTapped func()

	focused, focusVisible, pointerDown bool
}

var (
	_ fyne.Tappable     = (*chip)(nil)
	_ fyne.Focusable    = (*chip)(nil)
	_ desktop.Mouseable = (*chip)(nil)
)

func newChip(name string, count int, dot color.Color, tapped func()) *chip {
	c := &chip{name: name, count: count, dot: dot, OnTapped: tapped}
	c.ExtendBaseWidget(c)
	return c
}

// setChosen marks the chip as the one chosen of its row, or not.
func (c *chip) setChosen(chosen bool) {
	if c.chosen != chosen {
		c.chosen = chosen
		c.Refresh()
	}
}

func (c *chip) Tapped(*fyne.PointEvent) {
	if c.OnTapped != nil {
		c.OnTapped()
	}
}

func (c *chip) MouseDown(*desktop.MouseEvent) { c.pointerDown = true }
func (c *chip) MouseUp(*desktop.MouseEvent)   { c.pointerDown = false }

// FocusGained shows the focus ring only when the keyboard brought the focus:
// not for a click, nor for focus given from code while the keyboard was not
// in use.
func (c *chip) FocusGained() {
	c.focused, c.focusVisible = true, !c.pointerDown && !base.QuietFocus()
	c.Refresh()
}

// FocusRingShown implements base.RingShower.
func (c *chip) FocusRingShown() bool { return c.focused && c.focusVisible }

// keyed shows the ring once a key is typed: the keyboard is in use.
func (c *chip) keyed() {
	if c.focused && !c.focusVisible {
		c.focusVisible = true
		c.Refresh()
	}
}

func (c *chip) FocusLost() {
	c.focused, c.focusVisible = false, false
	c.Refresh()
}

func (c *chip) TypedRune(r rune) {
	c.keyed()
	if r == ' ' {
		c.Tapped(nil)
	}
}

func (c *chip) TypedKey(e *fyne.KeyEvent) {
	c.keyed()
	switch e.Name {
	case fyne.KeyReturn, fyne.KeyEnter:
		c.Tapped(nil)
	}
}

func (c *chip) CreateRenderer() fyne.WidgetRenderer {
	c.ExtendBaseWidget(c)
	r := &chipRenderer{
		c:      c,
		shadow: base.NewShadow(base.CardShadow, chipHeight/2),
		ground: canvas.NewRectangle(color.Transparent),
		dot:    canvas.NewCircle(color.Transparent),
		name:   canvas.NewText(c.name, color.Black),
		count:  canvas.NewText("", color.Black),
		ring:   base.NewFocusRing(chipHeight/2, 2),
	}
	r.ground.CornerRadius = chipHeight / 2
	r.name.TextSize, r.count.TextSize = style.CaptionSize, style.CaptionSize
	r.name.TextStyle.Bold = true
	r.Refresh()
	return r
}

type chipRenderer struct {
	c           *chip
	shadow      *base.Shadow
	ground      *canvas.Rectangle
	dot         *canvas.Circle
	name, count *canvas.Text
	ring        *base.FocusRing
}

func (r *chipRenderer) MinSize() fyne.Size {
	width := 2*chipPadding + r.name.MinSize().Width
	if r.c.dot != nil {
		width += chipDot + chipSpace
	}
	if r.count.Text != "" {
		width += chipSpace + r.count.MinSize().Width
	}
	return fyne.NewSize(width, chipHeight)
}

func (r *chipRenderer) Layout(size fyne.Size) {
	r.shadow.Layout(size)
	r.ground.Resize(size)
	r.ring.Layout(size)
	x := chipPadding
	if r.c.dot != nil {
		r.dot.Move(fyne.NewPos(x, (size.Height-chipDot)/2))
		r.dot.Resize(fyne.NewSize(chipDot, chipDot))
		x += chipDot + chipSpace
	}
	for _, t := range []*canvas.Text{r.name, r.count} {
		if t.Text == "" {
			continue
		}
		text := t.MinSize()
		t.Move(fyne.NewPos(x, (size.Height-text.Height)/2))
		t.Resize(text)
		x += text.Width + chipSpace
	}
}

func (r *chipRenderer) Refresh() {
	c, th, v := r.c, r.c.Theme(), style.Variant()
	ground := style.ToNRGBA(th.Color(style.ColorNamePopoverBG, v))
	fg, dimmed := th.Color(theme.ColorNameForeground, v), th.Color(style.ColorNameDimmed, v)
	r.ground.StrokeWidth = 0
	if c.chosen {
		accent := style.ToNRGBA(th.Color(style.ColorNameAccentBG, v))
		ground = base.Lerp(ground, accent, chipChosen)
		r.ground.StrokeColor, r.ground.StrokeWidth = accent, 1.5
		fg = th.Color(style.ColorNameAccent, v)
		dimmed = fg
	}
	r.ground.FillColor = ground
	r.name.Text, r.name.Color = c.name, fg
	r.count.Text, r.count.Color = "", dimmed
	if c.count >= 0 {
		r.count.Text = strconv.Itoa(c.count)
	}
	if c.dot != nil {
		r.dot.FillColor = c.dot
		r.dot.Show()
	} else {
		r.dot.Hide()
	}
	r.ring.SetVisible(c.focused && c.focusVisible, th.Color(theme.ColorNameFocus, v))
	r.shadow.Refresh()
	r.Layout(c.Size())
	for _, o := range []fyne.CanvasObject{r.ground, r.dot, r.name, r.count} {
		o.Refresh()
	}
}

func (r *chipRenderer) Objects() []fyne.CanvasObject {
	return append(r.shadow.Objects(), r.ground, r.dot, r.name, r.count, r.ring.Object())
}

func (r *chipRenderer) Destroy() {}

// chipRow lays chips out side by side, with room around them for their
// shadows, scrolling sideways when they don't fit. It scrolls the chip at
// chosen into view, until the row is scrolled by hand.
func chipRow(chips []*chip, chosen int) fyne.CanvasObject {
	objects := make([]fyne.CanvasObject, len(chips))
	for i, c := range chips {
		objects[i] = c
	}
	row := container.New(layout.NewCustomPaddedHBoxLayout(chipGap), objects...)
	scroll := container.NewHScroll(container.New(layout.NewCustomPaddedLayout(chipShade, chipShade, chipShade, chipShade), row))
	reveal := &revealChip{scroll: scroll}
	if chosen >= 0 && chosen < len(chips) {
		reveal.chip = chips[chosen]
	}
	return container.New(reveal, container.NewThemeOverride(scroll, noScrollBars{}))
}

// revealChip lays out a row of chips, scrolling it so that one of them
// shows whole, each time the row's size changes, until the row is scrolled
// by hand: a row is laid out narrow before it gets its width.
type revealChip struct {
	scroll *container.Scroll
	chip   *chip
	// offset is where the row was scrolled to last.
	offset float32
}

func (r *revealChip) MinSize(objects []fyne.CanvasObject) fyne.Size { return objects[0].MinSize() }

func (r *revealChip) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Move(fyne.Position{})
	objects[0].Resize(size)
	if r.chip == nil || size.Width <= 0 {
		return
	}
	if r.scroll.Offset.X != r.offset {
		r.chip = nil // scrolled by hand
		return
	}
	// The row lies chipShade in, and keeps that much room past the chip.
	right := r.chip.Position().X + r.chip.Size().Width + 2*chipShade
	r.offset = max(0, right-size.Width)
	if r.scroll.Offset.X != r.offset {
		r.scroll.Offset.X = r.offset
		r.scroll.Refresh()
	}
}

// noScrollBars is the application's theme with no scroll bars: a row of
// chips cut off at the edge already says it scrolls, and a bar would cross
// the map under it.
type noScrollBars struct{}

func (noScrollBars) current() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (t noScrollBars) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	return t.current().Color(n, v)
}

func (t noScrollBars) Font(s fyne.TextStyle) fyne.Resource { return t.current().Font(s) }

func (t noScrollBars) Icon(n fyne.ThemeIconName) fyne.Resource { return t.current().Icon(n) }

func (t noScrollBars) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameScrollBar, theme.SizeNameScrollBarSmall:
		return 0
	}
	return t.current().Size(n)
}

// chooseChip marks the chip at i as the chosen one of chips.
func chooseChip(chips []*chip, i int) {
	for j, c := range chips {
		c.setChosen(j == i)
	}
}
