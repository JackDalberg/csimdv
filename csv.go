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

//func (c *CSV) Rows() iter.Seq[iter.Seq[string]] {
//	return func(yield func(iter.Seq[string]) bool) {
//	}
//}
//
//func (c *CSV) Row(i int)
