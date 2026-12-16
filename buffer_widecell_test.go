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
	Resize(width, height int)
}

// TestWideCellEdits checks that no edit leaves part of a wide cell behind, and
// that a RenderBuffer touches every column an edit changes.
func TestWideCellEdits(t *testing.T) {
	x := &Cell{Content: "x", Width: 1}
	wide := &Cell{Content: "世", Width: 2}

	tests := []struct {
		name string
		line []string
		edit func(e wideCellEditor)
		want []string
	}{
		{
			name: "narrow over head",
			line: []string{"a", "世", "", "b"},
			edit: func(e wideCellEditor) { e.SetCell(1, 0, x) },
			want: []string{"a", "x", " ", "b"},
		},
		{
			name: "narrow over placeholder",
			line: []string{"a", "世", "", "b"},
			edit: func(e wideCellEditor) { e.SetCell(2, 0, x) },
			want: []string{"a", " ", "x", "b"},
		},
		{
			name: "wide over narrow and head",
			line: []string{"a", "世", ""},
			edit: func(e wideCellEditor) { e.SetCell(0, 0, wide) },
			want: []string{"世", "", " "},
		},
		{
			name: "wide over placeholder",
			line: []string{"世", "", "b"},
			edit: func(e wideCellEditor) { e.SetCell(1, 0, wide) },
			want: []string{" ", "世", ""},
		},
		{
			name: "fill cuts wide cells at both edges",
			line: []string{"世", "", "世", "", "世", ""},
			edit: func(e wideCellEditor) { e.FillArea(x, Rect(1, 0, 4, 1)) },
			want: []string{" ", "x", "x", "x", "x", " "},
		},
		{
			name: "clear cuts wide cells at both edges",
			line: []string{"世", "", "世", "", "世", ""},
			edit: func(e wideCellEditor) { e.ClearArea(Rect(1, 0, 4, 1)) },
			want: []string{" ", " ", " ", " ", " ", " "},
		},
		{
			name: "insert before wide cell",
			line: []string{"a", "世", "", "b", " "},
			edit: func(e wideCellEditor) { e.InsertCellArea(1, 0, 1, nil, Rect(0, 0, 5, 1)) },
			want: []string{"a", " ", "世", "", "b"},
		},
		{
			name: "insert inside wide cell",
			line: []string{"a", "世", "", "b", " "},
			edit: func(e wideCellEditor) { e.InsertCellArea(2, 0, 1, nil, Rect(0, 0, 5, 1)) },
			want: []string{"a", " ", " ", " ", "b"},
		},
		{
			name: "insert pushes wide cell across edge",
			line: []string{"a", "b", "c", "世", ""},
			edit: func(e wideCellEditor) { e.InsertCellArea(0, 0, 1, nil, Rect(0, 0, 5, 1)) },
			want: []string{" ", "a", "b", "c", " "},
		},
		{
			name: "insert with wide cell across margin",
			line: []string{"a", "b", "世", "", "c"},
			edit: func(e wideCellEditor) { e.InsertCellArea(0, 0, 1, nil, Rect(0, 0, 3, 1)) },
			want: []string{" ", "a", "b", " ", "c"},
		},
		{
			name: "delete before wide cell",
			line: []string{"a", "世", "", "b"},
			edit: func(e wideCellEditor) { e.DeleteCellArea(0, 0, 1, nil, Rect(0, 0, 4, 1)) },
			want: []string{"世", "", "b", " "},
		},
		{
			name: "delete head of wide cell",
			line: []string{"a", "世", "", "b"},
			edit: func(e wideCellEditor) { e.DeleteCellArea(1, 0, 1, nil, Rect(0, 0, 4, 1)) },
			want: []string{"a", " ", "b", " "},
		},
		{
			name: "delete inside wide cell",
			line: []string{"a", "世", "", "b"},
			edit: func(e wideCellEditor) { e.DeleteCellArea(2, 0, 1, nil, Rect(0, 0, 4, 1)) },
			want: []string{"a", " ", "b", " "},
		},
		{
			name: "delete with wide cell across margin",
			line: []string{"a", "b", "世", "", "c"},
			edit: func(e wideCellEditor) { e.DeleteCellArea(0, 0, 1, nil, Rect(0, 0, 3, 1)) },
			want: []string{"b", " ", " ", " ", "c"},
		},
		{
			name: "delete at negative column",
			line: []string{"a", "b"},
			edit: func(e wideCellEditor) { e.DeleteCellArea(-1, 0, 1, nil, Rect(-1, 0, 3, 1)) },
			want: []string{"a", "b"},
		},
		{
			name: "narrowing cuts wide cell",
			line: []string{"a", "世", ""},
			edit: func(e wideCellEditor) { e.Resize(2, 1) },
			want: []string{"a", " "},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := cells(tt.want...)

			b := &Buffer{Lines: []Line{cells(tt.line...)}}
			tt.edit(b)
			if got := b.Lines[0]; !slices.Equal(got, want) {
				t.Errorf("Buffer: got %q, want %q", contents(got), tt.want)
			}

			r := NewRenderBuffer(len(tt.line), 1)
			r.Lines[0] = cells(tt.line...)
			before := slices.Clone(r.Lines[0])
			tt.edit(r)
			got := r.Lines[0]
			if !slices.Equal(got, want) {
				t.Errorf("RenderBuffer: got %q, want %q", contents(got), tt.want)
			}
			touched := r.Touched[0]
			for i := range min(len(before), len(got)) {
				if before[i] != got[i] && (touched == nil || i < touched.FirstCell || i >= touched.LastCell) {
					t.Errorf("column %d changed but is not touched: %+v", i, touched)
				}
			}
		})
	}
}

// cells builds a line from one entry per column, where "" is the placeholder
// that follows a wide cell.
func cells(cols ...string) Line {
	l := make(Line, len(cols))
	for i, s := range cols {
		if s != "" {
			l[i] = Cell{Content: s, Width: ansi.StringWidth(s)}
		}
	}
	return l
}

// contents lists a line's cells the way cells takes them.
func contents(l Line) []string {
	s := make([]string, len(l))
	for i, c := range l {
		s[i] = c.Content
	}
	return s
}
