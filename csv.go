package main

import "iter"

type CSV struct {
	// Holds up to ~4gb of data.
	data string
	// Fields in row-major order.
	fields []Span
	cols   int
}

type Span struct {
	Start, End uint32
}

func (c *CSV) Field(row, col int) string {
	r := c.fields[(c.cols*row)+col]
	return c.data[r.Start:r.End]
}

func (c *CSV) Fields() iter.Seq[string] {
	return func(yield func(string) bool) {
		for row := range len(c.fields) / c.cols {
			for col := range c.cols {
				field := c.Field(row, col)
				if !yield(field) {
					return
				}
			}
		}
	}
}

// ReadAll matches the encoding/csv.Reader so that my parsers may be compared.
func (c *CSV) ReadAll() ([][]string, error) {
	records := make([][]string, 0, len(c.fields)/c.cols)
	idx := 0
	row := make([]string, 0, c.cols)
	for field := range c.Fields() {
		row = append(row, field)
		if (idx+1)%c.cols == 0 {
			records = append(records, row)
			row = make([]string, 0, c.cols)
		}
	}
	return records, nil
}

//func (c *CSV) Rows() iter.Seq[iter.Seq[string]] {
//	return func(yield func(iter.Seq[string]) bool) {
//	}
//}
//
//func (c *CSV) Row(i int)
