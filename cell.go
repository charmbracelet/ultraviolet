package uv

import (
	"image/color"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// EmptyCell is a cell with a single space, width of 1, and no style or link.
var EmptyCell = Cell{Content: " ", Width: 1}

// Cell represents a single cell in the terminal screen.
type Cell struct {
	// Content is the [Cell]'s content, which consists of a single grapheme
	// cluster. Most of the time, this will be a single rune as well, but it
	// can also be a combination of runes that form a grapheme cluster.
	Content string

	// The style of the cell. Nil style means no style. Zero value prints a
	// reset sequence.
	Style Style

	// Link is the hyperlink of the cell.
	Link Link

	// Width is the mono-spaced width of the grapheme cluster.
	Width int
}

// NewCell creates a new cell from the given string grapheme. It will only use
// the first grapheme in the string and ignore the rest. The width of the cell
// is determined using the given width method.
func NewCell(method WidthMethod, gr string) *Cell {
	if len(gr) == 0 {
		return &Cell{}
	}
	if gr == " " {
		return EmptyCell.Clone()
	}
	return &Cell{
		Content: gr,
		Width:   method.StringWidth(gr),
	}
}

// String returns the string content of the cell excluding any styles, links,
// and escape sequences.
func (c *Cell) String() string {
	return c.Content
}

// Equal returns whether the cell is equal to the other cell.
func (c *Cell) Equal(o *Cell) bool {
	return o != nil &&
		c.Width == o.Width &&
		c.Content == o.Content &&
		c.Style.Equal(&o.Style) &&
		c.Link.Equal(&o.Link)
}

// IsZero returns whether the cell is an empty cell.
func (c *Cell) IsZero() bool {
	return *c == Cell{}
}

// isWidePlaceholder reports whether the cell is the continuation column of a
// wide cell, marked with a zero display width.
func (c *Cell) isWidePlaceholder() bool {
	return c != nil && c.Width == 0
}

// Clone returns a copy of the cell.
func (c *Cell) Clone() (n *Cell) {
	n = new(Cell)
	*n = *c
	return
}

// Empty makes the cell an empty cell by setting its content to a single space
// and width to 1.
func (c *Cell) Empty() {
	c.Content = " "
	c.Width = 1
}

// NewLink creates a new hyperlink with the given URL and parameters.
func NewLink(url string, params ...string) Link {
	return Link{
		URL:    url,
		Params: strings.Join(params, ":"),
	}
}

// Link represents a hyperlink in the terminal screen.
type Link struct {
	URL    string
	Params string
}

// String returns a string representation of the hyperlink.
func (h *Link) String() string {
	return h.URL
}

// Equal returns whether the hyperlink is equal to the other hyperlink.
func (h *Link) Equal(o *Link) bool {
	return o != nil && *h == *o
}

// IsZero returns whether the hyperlink is empty.
func (h *Link) IsZero() bool {
	return *h == Link{}
}

// These are the available text attributes that can be combined to create
// different styles.
const (
	AttrBold = 1 << iota
	AttrFaint
	AttrItalic
	AttrBlink
	AttrRapidBlink // Not widely supported
	AttrReverse
	AttrConceal
	AttrStrikethrough

	AttrReset = 0
)

// AttrSlowBlink is an alias for AttrBlink.
//
// Deprecated: Use [AttrBlink] instead.
const (
	AttrSlowBlink = AttrBlink
)

// Underline is the style of underline to use for text.
type Underline = ansi.Underline

// UnderlineStyle is the style of underline to use for text.
//
// Deprecated: Use [Underline] instead.
type UnderlineStyle = ansi.Underline

// These are the available underline styles.
const (
	UnderlineNone   = ansi.UnderlineNone
	UnderlineSingle = ansi.UnderlineSingle
	UnderlineDouble = ansi.UnderlineDouble
	UnderlineCurly  = ansi.UnderlineCurly
	UnderlineDotted = ansi.UnderlineDotted
	UnderlineDashed = ansi.UnderlineDashed
)

// These are the available underline styles.
//
// Deprecated: Use the constants from [Underline] instead.
const (
	UnderlineStyleNone   = ansi.UnderlineNone
	UnderlineStyleSingle = ansi.UnderlineSingle
	UnderlineStyleDouble = ansi.UnderlineDouble
	UnderlineStyleCurly  = ansi.UnderlineCurly
	UnderlineStyleDotted = ansi.UnderlineDotted
	UnderlineStyleDashed = ansi.UnderlineDashed
)

// Style represents the style of a cell.
type Style struct {
	Fg             color.Color
	Bg             color.Color
	UnderlineColor color.Color
	Underline      Underline
	Attrs          uint8
}

// Equal returns true if the style is equal to the other style.
func (s *Style) Equal(o *Style) bool {
	return s.Attrs == o.Attrs &&
		s.Underline == o.Underline &&
		colorEqual(s.Fg, o.Fg) &&
		colorEqual(s.Bg, o.Bg) &&
		colorEqual(s.UnderlineColor, o.UnderlineColor)
}

// Styled wraps the given string with the style's ANSI sequences and resets.
func (s *Style) Styled(str string) string {
	if s.IsZero() {
		return str
	}
	return s.String() + str + ansi.ResetStyle
}

// String returns the ANSI SGR sequence for the style.
func (s *Style) String() string {
	if s.IsZero() {
		return ansi.ResetStyle
	}

	var b ansi.Style

	if s.Attrs != 0 { //nolint:nestif
		if s.Attrs&AttrBold != 0 {
			b = b.Bold()
		}
		if s.Attrs&AttrFaint != 0 {
			b = b.Faint()
		}
		if s.Attrs&AttrItalic != 0 {
			b = b.Italic(true)
		}
		if s.Attrs&AttrBlink != 0 {
			b = b.Blink(true)
		}
		if s.Attrs&AttrRapidBlink != 0 {
			b = b.RapidBlink(true)
		}
		if s.Attrs&AttrReverse != 0 {
			b = b.Reverse(true)
		}
		if s.Attrs&AttrConceal != 0 {
			b = b.Conceal(true)
		}
		if s.Attrs&AttrStrikethrough != 0 {
			b = b.Strikethrough(true)
		}
	}
	if s.Underline != UnderlineStyleNone {
		switch s.Underline {
		case UnderlineStyleSingle:
			b = b.Underline(true)
		case UnderlineStyleDouble:
			b = b.UnderlineStyle(UnderlineStyleDouble)
		case UnderlineStyleCurly:
			b = b.UnderlineStyle(UnderlineStyleCurly)
		case UnderlineStyleDotted:
			b = b.UnderlineStyle(UnderlineStyleDotted)
		case UnderlineStyleDashed:
			b = b.UnderlineStyle(UnderlineStyleDashed)
		}
	}
	if s.Fg != nil {
		b = b.ForegroundColor(s.Fg)
	}
	if s.Bg != nil {
		b = b.BackgroundColor(s.Bg)
	}
	if s.UnderlineColor != nil {
		b = b.UnderlineColor(s.UnderlineColor)
	}

	return b.String()
}

// Diff returns the ANSI sequence that sets the style as a diff from
// another style.
func (s *Style) Diff(from *Style) string {
	return StyleDiff(from, s)
}

// StyleDiff returns the SGR ANSI sequence necessary to transition from the
// "from" style to the "to" style.
func StyleDiff(from, to *Style) string {
	if from == nil && to == nil {
		return ""
	}
	if from != nil && to != nil && from.Equal(to) {
		return ""
	}
	if from == nil {
		return to.String()
	}
	if to == nil || to.IsZero() {
		// Resetting all styles is cheaper than calculating diffs.
		// "\x1b[m" is 3 bytes vs potentially much longer sequences.
		return ansi.ResetStyle
	}

	var tmp [128]byte
	return string(to.AppendDiff(tmp[:0], from))
}

// AppendDiff appends to dst the sequence [Style.Diff] returns, none when the
// styles are equal.
func (s *Style) AppendDiff(dst []byte, from *Style) []byte {
	if s.Equal(from) {
		return dst
	}
	if s.IsZero() {
		// Resetting all styles is cheaper than calculating diffs.
		// "\x1b[m" is 3 bytes vs potentially much longer sequences.
		return append(dst, ansi.ResetStyle...)
	}

	// TODO: Optimize further by checking if a full reset is cheaper than
	// calculating diffs. Often, it might be cheaper to reset everything and
	// then set the desired styles rather than calculating diffs. Also more
	// compatible with terminals that have buggy SGR implementations.

	// Each attribute goes in with a ";" after it, the last of which becomes
	// the "m".
	dst = append(dst, "\x1b["...)
	start := len(dst)

	if !colorEqual(from.Fg, s.Fg) {
		dst = appendColor(dst, s.Fg, '3')
	}
	if !colorEqual(from.Bg, s.Bg) {
		dst = appendColor(dst, s.Bg, '4')
	}
	if !colorEqual(from.UnderlineColor, s.UnderlineColor) {
		// TODO: Investigate this. For backward compatibility, we might want to
		// set this at the end instead. Because on terminals that don't support
		// underline color, this might mess up some other attributes if set in
		// the middle.
		dst = appendColor(dst, s.UnderlineColor, '5')
	}

	if from.Attrs != s.Attrs || from.Underline != s.Underline {
		dst = s.appendAttrs(dst, from)
	}

	if len(dst) == start { // an underline style without a code
		return append(dst, 'm')
	}
	dst[len(dst)-1] = 'm'
	return dst
}

// appendAttrs appends the attributes that differ from those of another style,
// each with a ";" after it.
func (s *Style) appendAttrs(dst []byte, from *Style) []byte {
	set, unset := s.Attrs&^from.Attrs, from.Attrs&^s.Attrs

	// We perform the resets first since they are single attributes and
	// shouldn't interfere with others being set. Bold and faint share theirs,
	// as the two blinks do, so the one that stays is set again.
	if unset&(AttrBold|AttrFaint) != 0 {
		dst = append(dst, "22;"...)
		set |= s.Attrs & (AttrBold | AttrFaint)
	}
	if unset&AttrItalic != 0 {
		dst = append(dst, "23;"...)
	}
	if from.Underline != s.Underline && s.Underline == UnderlineNone {
		dst = append(dst, "24;"...)
	}
	if unset&(AttrBlink|AttrRapidBlink) != 0 {
		dst = append(dst, "25;"...)
		set |= s.Attrs & (AttrBlink | AttrRapidBlink)
	}
	if unset&AttrReverse != 0 {
		dst = append(dst, "27;"...)
	}
	if unset&AttrConceal != 0 {
		dst = append(dst, "28;"...)
	}
	if unset&AttrStrikethrough != 0 {
		dst = append(dst, "29;"...)
	}

	if set&AttrBold != 0 {
		dst = append(dst, "1;"...)
	}
	if set&AttrFaint != 0 {
		dst = append(dst, "2;"...)
	}
	if set&AttrItalic != 0 {
		dst = append(dst, "3;"...)
	}
	if from.Underline != s.Underline && s.Underline == UnderlineSingle {
		// We only handle single underline here since others require more
		// specific handling at the end.
		dst = append(dst, "4;"...)
	}
	if set&AttrBlink != 0 {
		dst = append(dst, "5;"...)
	}
	if set&AttrRapidBlink != 0 {
		dst = append(dst, "6;"...)
	}
	if set&AttrReverse != 0 {
		dst = append(dst, "7;"...)
	}
	if set&AttrConceal != 0 {
		dst = append(dst, "8;"...)
	}
	if set&AttrStrikethrough != 0 {
		dst = append(dst, "9;"...)
	}

	// Handle special underline styles.
	if from.Underline != s.Underline && s.Underline > UnderlineSingle && s.Underline <= UnderlineDashed {
		dst = append(dst, '4', ':', '0'+s.Underline, ';')
	}
	return dst
}

// appendColor appends the attribute that sets a color, with a ";" after it.
// The kind is the first digit of its code: '3' the foreground, '4' the
// background, '5' the underline.
func appendColor(dst []byte, c color.Color, kind byte) []byte {
	switch c := c.(type) {
	case nil:
		return append(dst, kind, '9', ';')
	case ansi.BasicColor:
		switch {
		case kind == '5': // underlines have no codes for the basic colors
			return appendIndexed(dst, byte(c), kind)
		case c > ansi.BrightWhite:
			return append(dst, kind, '9', ';')
		case c < ansi.BrightBlack:
			return append(dst, kind, '0'+byte(c), ';')
		case kind == '3':
			return append(dst, '9', '0'+byte(c-ansi.BrightBlack), ';')
		default:
			return append(dst, '1', '0', '0'+byte(c-ansi.BrightBlack), ';')
		}
	case ansi.IndexedColor:
		return appendIndexed(dst, byte(c), kind)
	default:
		r, g, b, _ := c.RGBA()
		dst = append(dst, kind, '8', ';', '2', ';')
		dst = append(appendUint8(dst, channel(r)), ';')
		dst = append(appendUint8(dst, channel(g)), ';')
		return append(appendUint8(dst, channel(b)), ';')
	}
}

// channel is a color channel of [color.Color.RGBA] in 8 bits, as ansi writes it.
func channel(x uint32) uint8 {
	if x > 0xff {
		x >>= 8
	}
	return uint8(x) //nolint:gosec
}

// appendIndexed appends the attribute for one of the 256 indexed colors.
func appendIndexed(dst []byte, c, kind byte) []byte {
	dst = append(dst, kind, '8', ';', '5', ';')
	return append(appendUint8(dst, c), ';')
}

// appendUint8 appends n in decimal.
func appendUint8(dst []byte, n uint8) []byte {
	if n >= 100 {
		dst = append(dst, '0'+n/100)
	}
	if n >= 10 {
		dst = append(dst, '0'+n/10%10)
	}
	return append(dst, '0'+n%10)
}

// colorEqual reports whether a terminal shows c and o as the same color. The
// terminal draws a palette color from the user's theme, so one equals only the
// same palette entry, never the RGB value it has by default.
func colorEqual(c, o color.Color) bool {
	if c == nil && o == nil {
		return true
	}
	if c == nil || o == nil {
		return false
	}
	if ci, oi := paletteIndex(c), paletteIndex(o); ci >= 0 || oi >= 0 {
		return ci == oi
	}
	cr, cg, cb, ca := c.RGBA()
	or, og, ob, oa := o.RGBA()
	return cr == or && cg == og && cb == ob && ca == oa
}

// paletteIndex returns the palette entry c selects, or -1 for any other color.
func paletteIndex(c color.Color) int {
	switch c := c.(type) {
	case ansi.BasicColor:
		return int(c)
	case ansi.IndexedColor:
		return int(c)
	}
	return -1
}

// IsZero returns true if the style is empty.
func (s *Style) IsZero() bool {
	return *s == Style{}
}

// ConvertStyle converts a style to respect the given color profile.
func ConvertStyle(s Style, p colorprofile.Profile) Style {
	switch p {
	case colorprofile.TrueColor:
		return s
	case colorprofile.ANSI, colorprofile.ANSI256:
	case colorprofile.Ascii:
		s.Fg = nil
		s.Bg = nil
		s.UnderlineColor = nil
	case colorprofile.NoTTY:
		return Style{}
	}

	if s.Fg != nil {
		s.Fg = p.Convert(s.Fg)
	}
	if s.Bg != nil {
		s.Bg = p.Convert(s.Bg)
	}
	if s.UnderlineColor != nil {
		s.UnderlineColor = p.Convert(s.UnderlineColor)
	}
	return s
}

// ConvertLink converts a hyperlink to respect the given color profile.
func ConvertLink(h Link, p colorprofile.Profile) Link {
	if p == colorprofile.NoTTY {
		return Link{}
	}
	return h
}
