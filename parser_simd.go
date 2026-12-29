//go:build goexperiment.simd

// Inspiration from https://chunkofcoal.com/posts/simd-csv/
package main

import (
	"math"
	"math/bits"
	"simd"
	"unsafe"
)

type simdParser struct {
	src         []byte
	originalLen int
}

func SIMDParseCSV(src []byte) CSV {
	originalLen := len(src)
	// Add padding to multiple of 64.
	clone := make([]byte, ((len(src)+63)/64)*64)
	copy(clone[:originalLen], src)
	p := simdParser{
		src:         clone,
		originalLen: originalLen,
	}
	return p.parseCSV()
}

func (p *simdParser) parseCSV() CSV {
	commas, newlines := p.classifyBytes()
	return p.buildCSV(commas, newlines)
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

func (p *simdParser) buildCSV(commas, newlines []uint64) CSV {
	pos := 0
	fields := make([]Span, 0, 64)
	// cols will be set after the first row is parsed for schemaless csv record parsing.
	cols := math.MaxInt
	for pos < p.originalLen {
		// Since we pad the end, we need to make sure we dont copy that into the field.
		nlPos := min(nextBit(newlines, pos), p.originalLen)
		commaPos := nextBit(commas, pos)
		// Handle all but last entry for this row.
		for commaPos < nlPos {
			fields = appendField(fields, p.src, pos, commaPos)
			pos = commaPos + 1
			commaPos = nextBit(commas, pos)
		}
		fields = appendField(fields, p.src, pos, nlPos)
		// Last row was collected.
		if nlPos >= p.originalLen {
			break
		}
		// Skip past CRLF to start next row.
		pos = nlPos + 1
		if p.src[nlPos] == '\r' && nlPos+1 < len(p.src) && p.src[nlPos+1] == '\n' {
			pos += 1
		}
		cols = min(cols, len(fields))
	}

	source := p.src
	p.src = nil
	csv := CSV{
		data:   unsafe.String(unsafe.SliceData(source), p.originalLen),
		fields: fields,
		cols:   cols,
	}
	return csv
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

func appendField(row []Span, src []byte, start, end int) []Span {
	// Csv string with potentially escaped quotes that we need to remove.
	if end-start >= 2 && src[start] == '"' && src[end-1] == '"' {
		raw := src[start+1 : end-1]
		n := len(raw)
		cursor := start + 1
		for i := 0; i < n; i++ {
			if raw[i] == '"' && i+1 < n && raw[i+1] == '"' {
				src[cursor] = '"'
				i += 1
			} else {
				src[cursor] = raw[i]
			}
			cursor += 1
		}
		row = append(row, Span{Start: uint32(start + 1), End: uint32(cursor)})
	} else {
		row = append(row, Span{Start: uint32(start), End: uint32(end)})
	}
	return row
}
