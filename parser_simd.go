//go:build goexperiment.simd

// Inspiration from https://chunkofcoal.com/posts/simd-csv/
package main

import (
	"bytes"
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
	if originalLen == 0 {
		return CSV{}
	}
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
		// Only need \n since CSV supports '\n' or '\r\n'
		vLF := simd.BroadcastUint8s('\n')
		// Need to send this to PrefixXor so midway doesn't do dispatch and instead rerwites it.
		allOnes := simd.BroadcastUint64s(^uint64(0))

		// src is padded to be divisible by 64, so take 64 length chunks.
		for ; i+64 <= len(src); i += 64 {
			var accComma, accDQuote, accNewline simd.Uint64s
			for off := 0; off < 64; off += lanes {
				input := simd.LoadUint8s(src[i+off : i+off+lanes])
				shift := uint64(off)
				accComma = accComma.Or(PackMask8s(input.Equal(vComma), shift))
				accDQuote = accDQuote.Or(PackMask8s(input.Equal(vDQuote), shift))
				accNewline = accNewline.Or(PackMask8s(input.Equal(vLF), shift))
			}

			comma := UnpackBitset64(accComma)
			dquote := UnpackBitset64(accDQuote)
			newline := UnpackBitset64(accNewline)

			inside := PrefixXor(dquote, allOnes)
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
		case '\n':
			if !carry {
				newlines[i/64] |= 1 << (uint(i) & 63)
			}
		}
	}
	return commas, newlines
}

func (p *simdParser) buildCSV(commas, newlines []uint64) CSV {
	var commasCnt, newlinesCnt int
	for i := range commas {
		commasCnt += bits.OnesCount64(commas[i])
		newlinesCnt += bits.OnesCount64(newlines[i])
	}
	// Since final newline is optional, we add 1 if the newline was excluded.
	if p.src[p.originalLen-1] != '\n' {
		newlinesCnt += 1
	}
	fieldsLen := commasCnt + newlinesCnt
	fields := make([]Span, 0, fieldsLen)
	// cols is the total number of fields / newlines.
	cols := fieldsLen / newlinesCnt
	pos := 0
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
		// Handle '\r\n' and '\n'
		if p.src[nlPos-1] == '\r' {
			fields = appendField(fields, p.src, pos, nlPos-1)
		} else {
			fields = appendField(fields, p.src, pos, nlPos)
		}
		// Last row was collected.
		if nlPos >= p.originalLen {
			break
		}
		// Skip past '\n' to start next row.
		pos = nlPos + 1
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
		// No escaped quotes.
		if bytes.IndexByte(raw, '"') < 0 {
			return append(row, Span{Start: uint32(start + 1), End: uint32(end - 1)})
		}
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
