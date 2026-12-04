package main

import (
	"bytes"
	"log"
	"strings"
)

type CSV struct {
	header  []string
	records [][]string
}

type TypedCSV struct{}

type parser struct {
	src    []byte
	cursor int
}

//func ParseTypedCSV(formatter func(...string)) *TypedCSV {
//	return nil
//}

func ParseRawCSV(src []byte, hasHeader bool) *CSV {
	csv := &CSV{}
	p := parser{src: src}
	if hasHeader {
		csv.header = p.parseHeader()
	}
	csv.records = p.parseRecords()
	// Optional ending CRLF
	_ = p.tryParseCRLF()
	if p.cursor < len(p.src) {
		log.Fatalf("parser finished before consuming whole csv: srcLen %d cursorPos %d\n", len(p.src), p.cursor)
	}
	return csv
}

func (p *parser) parseHeader() []string {
	header := p.parseFields()
	if !p.tryParseCRLF() {
		panic("csv header must end with CRLF (\\r\\n | \\n)")
	}
	return header
}

func (p *parser) parseRecords() [][]string {
	records := [][]string{p.parseFields()}
	for p.tryParseCRLF() && p.cursor < len(p.src) {
		records = append(records, p.parseFields())
	}
	return records
}

func (p *parser) parseFields() []string {
	fields := []string{p.parseField()}
	for p.tryParseExact(",") {
		fields = append(fields, p.parseField())
	}
	return fields
}

func (p *parser) parseField() string {
	s, ok := p.tryParseEscaped()
	if ok {
		return s
	}
	return p.parseUnescaped()
}

func (p *parser) parseUnescaped() string {
	start := p.cursor
	for p.tryParseTextdata() {
	}
	end := p.cursor
	return string(p.src[start:end])
}

func (p *parser) tryParseEscaped() (string, bool) {
	escaped := p.tryParseExact("\"")
	if !escaped {
		return "", false
	}
	var sb strings.Builder
	inEscaped := true
	for p.cursor < len(p.src) && inEscaped {
		cur := p.src[p.cursor]
		switch {
		case p.tryParseTextdata():
			sb.WriteByte(cur)
		case p.tryParseExact(","):
			sb.WriteByte(',')
		case p.tryParseExact("\n"):
			sb.WriteByte('\n')
		case p.tryParseExact("\r\n"):
			sb.WriteString("\r\n")
		case p.tryParseExact("\"\""):
			sb.WriteByte('"')
		// End of escaped
		case p.tryParseExact("\""):
			inEscaped = false
		}
	}
	return sb.String(), true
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

// Accepts '\r\n' or '\n'.
func (p *parser) tryParseCRLF() bool {
	return p.tryParseExact("\n") || p.tryParseExact("\r\n")
}

func (p *parser) tryParseExact(word string) bool {
	n := len(word)
	if p.cursor+n <= len(p.src) && bytes.Equal(p.src[p.cursor:p.cursor+n], []byte(word)) {
		p.cursor += n
		return true
	}
	return false
}
