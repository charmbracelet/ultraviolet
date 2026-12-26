package uv

import (
	"slices"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// wideCellEditor is what TestWideCellEdits runs each edit through, so that it
// runs on both a Buffer and a RenderBuffer.
type wideCellEditor interface {
	SetCell(x, y int, c *Cell)
	FillArea(c *Cell, area Rectangle)
	ClearArea(area Rectangle)
	InsertCellArea(x, y, n int, c *Cell, area Rectangle)
	DeleteCellArea(x, y, n int, c *Cell, area Rectangle)
	InsertLineArea(y, n int, c *Cell, area Rectangle)
	DeleteLineArea(y, n int, c *Cell, area Rectangle)
	Resize(width, height int)
}

// TestWideCellEdits checks that no edit leaves part of a wide cell behind, and
// that a RenderBuffer touches every cell an edit changes. Each row is a string
// in which a wide character takes up two columns.
func TestWideCellEdits(t *testing.T) {
	x := &Cell{Content: "x", Width: 1}
	wide := &Cell{Content: "世", Width: 2}

	tests := []struct {
		name  string
		lines []string
		edit  func(e wideCellEditor)
		want  []string
	}{
		{
			name:  "narrow over head",
			lines: []string{"a世b"},
			edit:  func(e wideCellEditor) { e.SetCell(1, 0, x) },
			want:  []string{"ax b"},
		},
		{
			name:  "narrow over placeholder",
			lines: []string{"a世b"},
			edit:  func(e wideCellEditor) { e.SetCell(2, 0, x) },
			want:  []string{"a xb"},
		},
		{
			name:  "wide over narrow and head",
			lines: []string{"a世"},
			edit:  func(e wideCellEditor) { e.SetCell(0, 0, wide) },
			want:  []string{"世 "},
		},
		{
			name:  "wide over placeholder",
			lines: []string{"世b"},
			edit:  func(e wideCellEditor) { e.SetCell(1, 0, wide) },
			want:  []string{" 世"},
		},
		{
			name:  "fill cuts wide cells at both edges",
			lines: []string{"世世世"},
			edit:  func(e wideCellEditor) { e.FillArea(x, Rect(1, 0, 4, 1)) },
			want:  []string{" xxxx "},
		},
		{
			name:  "clear cuts wide cells at both edges",
			lines: []string{"世世世"},
			edit:  func(e wideCellEditor) { e.ClearArea(Rect(1, 0, 4, 1)) },
			want:  []string{"      "},
		},
		{
			name:  "insert before wide cell",
			lines: []string{"a世b "},
			edit:  func(e wideCellEditor) { e.InsertCellArea(1, 0, 1, nil, Rect(0, 0, 5, 1)) },
			want:  []string{"a 世b"},
		},
		{
			name:  "insert inside wide cell",
			lines: []string{"a世b "},
			edit:  func(e wideCellEditor) { e.InsertCellArea(2, 0, 1, nil, Rect(0, 0, 5, 1)) },
			want:  []string{"a   b"},
		},
		{
			name:  "insert pushes wide cell across edge",
			lines: []string{"abc世"},
			edit:  func(e wideCellEditor) { e.InsertCellArea(0, 0, 1, nil, Rect(0, 0, 5, 1)) },
			want:  []string{" abc "},
		},
		{
			name:  "insert with wide cell across margin",
			lines: []string{"ab世c"},
			edit:  func(e wideCellEditor) { e.InsertCellArea(0, 0, 1, nil, Rect(0, 0, 3, 1)) },
			want:  []string{" ab c"},
		},
		{
			name:  "delete before wide cell",
			lines: []string{"a世b"},
			edit:  func(e wideCellEditor) { e.DeleteCellArea(0, 0, 1, nil, Rect(0, 0, 4, 1)) },
			want:  []string{"世b "},
		},
		{
			name:  "delete head of wide cell",
			lines: []string{"a世b"},
			edit:  func(e wideCellEditor) { e.DeleteCellArea(1, 0, 1, nil, Rect(0, 0, 4, 1)) },
			want:  []string{"a b "},
		},
		{
			name:  "delete inside wide cell",
			lines: []string{"a世b"},
			edit:  func(e wideCellEditor) { e.DeleteCellArea(2, 0, 1, nil, Rect(0, 0, 4, 1)) },
			want:  []string{"a b "},
		},
		{
			name:  "delete with wide cell across margin",
			lines: []string{"ab世c"},
			edit:  func(e wideCellEditor) { e.DeleteCellArea(0, 0, 1, nil, Rect(0, 0, 3, 1)) },
			want:  []string{"b   c"},
		},
		{
			name:  "delete at negative column",
			lines: []string{"ab"},
			edit:  func(e wideCellEditor) { e.DeleteCellArea(-1, 0, 1, nil, Rect(-1, 0, 3, 1)) },
			want:  []string{"ab"},
		},
		{
			name:  "insert line with wide cells across margins",
			lines: []string{"a世世", "ab世c"},
			edit:  func(e wideCellEditor) { e.InsertLineArea(0, 1, nil, Rect(2, 0, 2, 2)) },
			want:  []string{"a    ", "ab  c"},
		},
		{
			name:  "delete line with wide cells across margins",
			lines: []string{"ab世c", "a世世"},
			edit:  func(e wideCellEditor) { e.DeleteLineArea(0, 1, nil, Rect(2, 0, 2, 2)) },
			want:  []string{"ab  c", "a    "},
		},
		{
			name:  "narrowing cuts wide cell",
			lines: []string{"a世"},
			edit:  func(e wideCellEditor) { e.Resize(2, 1) },
			want:  []string{"a "},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := rows(tt.want)

			b := &Buffer{Lines: rows(tt.lines)}
			tt.edit(b)
			for y, got := range b.Lines {
				if !slices.Equal(got, want[y]) {
					t.Errorf("Buffer line %d: got %q, want %q", y, contents(got), contents(want[y]))
				}
			}

			before := rows(tt.lines)
			r := NewRenderBuffer(len(before[0]), len(before))
			r.Lines = rows(tt.lines)
			tt.edit(r)
			for y, got := range r.Lines {
				if !slices.Equal(got, want[y]) {
					t.Errorf("RenderBuffer line %d: got %q, want %q", y, contents(got), contents(want[y]))
				}
				touched := r.Touched[y]
				for x := range min(len(before[y]), len(got)) {
					if before[y][x] != got[x] && (touched == nil || x < touched.FirstCell || x >= touched.LastCell) {
						t.Errorf("cell (%d, %d) changed but is not touched: %+v", x, y, touched)
					}
				}
			}
		})
	}
}

// rows builds a line from each string, giving a wide character its
// placeholder.
func rows(ss []string) []Line {
	lines := make([]Line, len(ss))
	for i, s := range ss {
		for _, r := range s {
			w := ansi.StringWidth(string(r))
			lines[i] = append(lines[i], Cell{Content: string(r), Width: w})
			for range w - 1 {
				lines[i] = append(lines[i], Cell{})
			}
		}
	}
	return lines
}

// contents lists a line's cells, with "" for a placeholder.
func contents(l Line) []string {
	s := make([]string, len(l))
	for i, c := range l {
		s[i] = c.Content
	}
	return s
}

func TestSetOverlappingWideCell(t *testing.T) {
	for _, render := range []bool{false, true} {
		b := NewRenderBuffer(4, 1)
		b.Lines = rows([]string{"a世b"})
		source := b.CellAt(1, 0)
		if render {
			b.SetCell(0, 0, source)
		} else {
			b.Buffer.SetCell(0, 0, source)
		}
		want := rows([]string{"世 b"})[0]
		if !slices.Equal(b.Lines[0], want) {
			t.Errorf("render=%v: got %q, want %q", render, contents(b.Lines[0]), contents(want))
		}
	}
}
