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
	flat := make([]string, 0, len(c.fields))
	for field := range c.Fields() {
		flat = append(flat, field)
	}
	numRows := len(c.fields) / c.cols
	records := make([][]string, numRows)
	for r := range numRows {
		start := r * c.cols
		records[r] = flat[start : start+c.cols : start+c.cols]
	}
	return records, nil
}

//func (c *CSV) Rows() iter.Seq[iter.Seq[string]] {
//	return func(yield func(iter.Seq[string]) bool) {
//	}
//}
//
//func (c *CSV) Row(i int)
