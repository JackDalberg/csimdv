package main

import (
	"bytes"
	"log"
	"slices"
	"unsafe"
)

type parser struct {
	src    []byte
	cursor int
}

// Evevtunally when I want to allow schemas.
//func ParseTypedCSV(formatter func(...string)) *TypedCSV {
//	return nil
//}

func ParseCSV(src []byte) *CSV {
	p := parser{src: slices.Clone(src)}
	csv := p.parseCSV()
	if p.cursor < len(p.src) {
		log.Fatalf("parser finished before consuming whole csv: srcLen %d cursorPos %d\n", len(p.src), p.cursor)
	}
	return csv
}

func (p *parser) parseCSV() *CSV {
	fields := p.parseFields()
	// Rectangular CSVs only.
	cols := len(fields)
	for p.tryParseNewline() && p.cursor < len(p.src) {
		fields = append(fields, p.parseFields()...)
	}
	// Optional ending CRLF
	_ = p.tryParseNewline()

	// Transfer ownership of the byte slice then convert to unsafe.String.
	byteData := p.src
	p.src = nil
	csv := &CSV{
		data:   unsafe.String(unsafe.SliceData(byteData), len(byteData)),
		fields: fields,
		cols:   cols,
	}
	return csv
}

func (p *parser) parseFields() []Span {
	fields := []Span{p.parseField()}
	for p.tryParseExact(',') {
		fields = append(fields, p.parseField())
	}
	return fields
}

func (p *parser) parseField() Span {
	s, ok := p.tryParseEscaped()
	if ok {
		return s
	}
	return p.parseUnescaped()
}

func (p *parser) parseUnescaped() Span {
	start := p.cursor
	for p.tryParseTextdata() {
	}
	end := p.cursor
	return Span{Start: uint32(start), End: uint32(end)}
}

func (p *parser) tryParseEscaped() (Span, bool) {
	escaped := p.tryParseExact('"')
	if !escaped {
		return Span{}, false
	}

	inEscaped := true
	start := uint32(p.cursor)
	spanCursor := p.cursor
	for p.cursor < len(p.src) && inEscaped {
		cur := p.src[p.cursor]
		switch {
		case p.tryParseTextdata():
			p.src[spanCursor] = cur

		case p.tryParseExact(','):
			p.src[spanCursor] = ','

		case p.tryParseExact('\n'):
			p.src[spanCursor] = '\n'

		case p.tryParseExact('\r', '\n'):
			p.src[spanCursor] = '\r'
			spanCursor += 1
			p.src[spanCursor] = '\n'

		case p.tryParseExact('"', '"'):
			p.src[spanCursor] = '"'

		case p.tryParseExact('"'):
			inEscaped = false
		}
		spanCursor += 1
	}
	return Span{Start: start, End: uint32(spanCursor - 1)}, true
}

// Defined in RFC 4180 Section 2 as TEXTDATA.
func (p *parser) tryParseTextdata() bool {
	if p.cursor >= len(p.src) {
		return false
	}
	r := p.src[p.cursor]
	switch {
	// %x20-7E ( )-(~) excluding %x22 (") and %x2C (,).
	case ' ' <= r && r <= '~' && r != '"' && r != ',':
		p.cursor += 1
		return true
	default:
		return false
	}
}

func (p *parser) tryParseNewline() bool {
	return p.tryParseExact('\n') || p.tryParseExact('\r', '\n')
}

func (p *parser) tryParseExact(word ...byte) bool {
	n := len(word)
	if p.cursor+n <= len(p.src) && bytes.Equal(p.src[p.cursor:p.cursor+n], word) {
		p.cursor += n
		return true
	}
	return false
}
