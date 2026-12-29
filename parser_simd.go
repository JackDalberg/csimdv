//go:build goexperiment.simd

// Inspiration from https://chunkofcoal.com/posts/simd-csv/
package main

import (
	"iter"
	"math/bits"
	"simd"
	"strings"
)

type simdCSV struct {
	Records [][]string
}

func (s *simdCSV) Fields() iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, row := range s.Records {
			for _, field := range row {
				if !yield(field) {
					return
				}
			}
		}
	}
}

type simdParser struct {
	src         []byte
	originalLen int
}

func SIMDParseRawCSV(src []byte) *simdCSV {
	csv := &simdCSV{}
	originalLen := len(src)
	// Add padding to multiple of 64.
	clone := make([]byte, ((len(src)+63)/64)*64)
	copy(clone[:originalLen], src)
	p := simdParser{
		src:         clone,
		originalLen: originalLen,
	}
	allRecords := p.parseAllRecords()
	csv.Records = allRecords
	return csv
}

func (p *simdParser) parseAllRecords() [][]string {
	commas, newlines := p.classifyBytes()
	records := p.collectRecords(commas, newlines)
	return records
}

func (p *simdParser) classifyBytes() (commas, newlines []uint64) {
	// Go does not like simd being used in methods, but this works.
	return classifyBytes(p.src)
}

func classifyBytes(src []byte) (commas, newlines []uint64) {
	bitsetWords := len(src) / 64
	commas = make([]uint64, bitsetWords)
	newlines = make([]uint64, bitsetWords)

	i := 0
	carry := false
	// SIMD bulk.
	if lanes := VectorByteWidth(); lanes > 0 {
		vComma := simd.BroadcastUint8s(',')
		vDQuote := simd.BroadcastUint8s('"')
		vCR := simd.BroadcastUint8s('\r')
		vLF := simd.BroadcastUint8s('\n')

		// src is padded to be divisible by 64, so take 64 length chunks.
		for ; i+64 <= len(src); i += 64 {
			var accComma, accDQuote, accNewline simd.Uint64s
			for off := 0; off < 64; off += lanes {
				input := simd.LoadUint8s(src[i+off : i+off+lanes])
				shift := uint64(off)
				accComma = accComma.Or(PackMask8s(input.Equal(vComma), shift))
				accDQuote = accDQuote.Or(PackMask8s(input.Equal(vDQuote), shift))
				accNewline = accNewline.Or(PackMask8s(input.Equal(vLF).Or(input.Equal(vCR)), shift))
			}

			comma := UnpackBitset64(accComma)
			dquote := UnpackBitset64(accDQuote)
			newline := UnpackBitset64(accNewline)

			inside := PrefixXor(dquote)
			outside := ^inside
			if carry {
				outside = inside
			}
			carry = carry != ((inside >> 63) != 0)

			word := i / 64
			commas[word] = comma & outside
			newlines[word] = newline & outside
		}
	}
	// Scalar tail.
	for ; i < len(src); i++ {
		switch src[i] {
		case '"':
			carry = !carry
		case ',':
			if !carry {
				commas[i/64] |= 1 << (uint(i) & 63)
			}
		case '\r', '\n':
			if !carry {
				newlines[i/64] |= 1 << (uint(i) & 63)
			}
		}
	}
	return commas, newlines
}

func (p *simdParser) collectRecords(commas, newlines []uint64) [][]string {
	pos := 0
	records := make([][]string, 0)
	// cols will be set after the first row is parsed for schemaless csv record parsing.
	cols := 0
	for pos < p.originalLen {
		row := make([]string, 0, cols)
		// Since we pad the end, we need to make sure we dont copy that into the field.
		nlPos := min(nextBit(newlines, pos), p.originalLen)
		commaPos := nextBit(commas, pos)
		// Handle all but last entry for this row.
		for commaPos < nlPos {
			row = appendField(row, p.src, pos, commaPos)
			pos = commaPos + 1
			commaPos = nextBit(commas, pos)
		}
		row = appendField(row, p.src, pos, nlPos)
		records = append(records, row)
		// Last row was collected.
		if nlPos >= p.originalLen {
			break
		}
		// Skip past CRLF to start next row.
		pos = nlPos + 1
		if p.src[nlPos] == '\r' && nlPos+1 < len(p.src) && p.src[nlPos+1] == '\n' {
			pos += 1
		}
		cols = len(row)
	}
	return records
}

func nextBit(bitsets []uint64, pos int) int {
	// First, check same bitset.
	if set := bitsets[pos/64] >> (pos & 63); set != 0 {
		return bits.TrailingZeros64(set) + pos
	}
	for i := (pos / 64) + 1; i < len(bitsets); i++ {
		bitset := bitsets[i]
		if bitset == 0 {
			continue
		}
		// Find set bits.
		return bits.TrailingZeros64(bitset) + i*64
	}
	// None found, return last idx.
	return len(bitsets) * 64
}

func appendField(row []string, src []byte, start, end int) []string {
	// Csv string with potentially escaped quotes that we need to remove.
	if end-start >= 2 && src[start] == '"' && src[end-1] == '"' {
		raw := src[start+1 : end-1]
		var field strings.Builder
		n := len(raw)
		field.Grow(n)
		for i := 0; i < n; i++ {
			if raw[i] == '"' && i+1 < n && raw[i+1] == '"' {
				field.WriteByte('"')
				i += 1
			} else {
				field.WriteByte(raw[i])
			}
		}
		row = append(row, field.String())
	} else {
		row = append(row, string(src[start:end]))
	}
	return row
}
