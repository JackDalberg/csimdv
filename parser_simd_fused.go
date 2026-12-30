//go:build goexperiment.simd

// Inspiration from https://chunkofcoal.com/posts/simd-csv/
package main

import (
	"errors"
	"iter"
	"math/bits"
	"simd"
	"slices"
	"unsafe"
)

func SIMDFusedParseCSV(src []byte) (CSV, error) {
	return buildFusedCSV(src)
}

func buildFusedCSV(src []byte) (CSV, error) {
	originalLen := len(src)
	if originalLen == 0 {
		return CSV{}, errors.New("src has len 0")
	}

	lanes := VectorByteWidth()
	if lanes == 0 {
		return CSV{}, errors.New("simd is emulated, use scalar CSV parser instead")
	}

	// Add padding to multiple of 64.
	clone := make([]byte, ((len(src)+63)/64)*64)
	copy(clone[:originalLen], src)
	src = clone

	// Maybe a smarter way to guess this?
	fields := make([]Span, 0, 64)

	// Hoisted out of loop.
	vComma := simd.BroadcastUint8s(',')
	vDQuote := simd.BroadcastUint8s('"')
	// Only need '\n' since '\r\n' can be found from the '\n' part.
	vLF := simd.BroadcastUint8s('\n')
	// Need to send this to PrefixXor so midway doesn't do dispatch and instead specializes it.
	allOnes := simd.BroadcastUint64s(^uint64(0))
	// var delimBits, escapedBits uint64

	var ( // Parser state.
		fieldStart    int
		insideQuote   bool
		fieldEscaped  bool
		boundaryQuote uint64
		cols          int
	)

	// src is padded to be divisible by 64, so take 64 length chunks.
	for i := 0; i+64 <= len(src); i += 64 {
		var accComma, accDQuote, accNewline simd.Uint64s
		for off := 0; off < 64; off += lanes {
			input := simd.LoadUint8s(src[i+off : i+off+lanes])
			shift := uint64(off)
			accComma = accComma.Or(PackMask8s(input.Equal(vComma), shift))
			accDQuote = accDQuote.Or(PackMask8s(input.Equal(vDQuote), shift))
			accNewline = accNewline.Or(PackMask8s(input.Equal(vLF), shift))
		}

		comma := UnpackBitset64(accComma)
		newline := UnpackBitset64(accNewline)
		dquote := UnpackBitset64(accDQuote)

		escaped := dquote & ((dquote << 1) | boundaryQuote)
		boundaryQuote = dquote >> 63

		inside := PrefixXor(dquote, allOnes)
		outside := ^inside
		if insideQuote {
			outside = inside
		}
		insideQuote = insideQuote != ((inside >> 63) != 0)

		delim := (comma | newline) & outside

		firstRow := cols == 0 && newline != 0

		for idx := range BitIndices(delim) {
			end := i + idx
			// Adjust end if '\r\n'.
			if newline != 0 && newline&(1<<idx) != 0 && i+idx > 0 && src[i+idx-1] == '\r' {
				end -= 1
			}
			hasEscaped := fieldEscaped
			if !hasEscaped && escaped != 0 {
				lo := max(fieldStart-i, 0)
				hasEscaped = (escaped&((uint64(1)<<idx)-1))>>lo != 0
			}
			fields = appendField2(fields, src, fieldStart, end, hasEscaped)
			if firstRow && newline&(1<<idx) != 0 {
				cols = len(fields)
				estimated := cols * originalLen / (i + idx)
				// Guard against extrememly small first row allocating too much.
				estimated = min(estimated, originalLen/8)
				fields = slices.Grow(fields, estimated-cols)
				firstRow = false
			}
			fieldStart = i + idx + 1
			fieldEscaped = false
		}

		// Field went across chunk boundary.
		if fieldStart < i+64 {
			lo := max(fieldStart-i, 0)
			fieldEscaped = fieldEscaped || ((escaped >> lo) != 0)
		}

	}

	// Handle src ending without '\n' or '\r\n'.
	if src[originalLen-1] != '\n' {
		end := originalLen
		if end > 0 && src[end-1] == '\r' {
			end -= 1
		}
		fields = appendField2(fields, src, fieldStart, end, fieldEscaped)
		// Set cols if single line csv without '\n'.
		if cols == 0 {
			cols = len(fields)
		}
	}

	csv := CSV{
		data:   unsafe.String(unsafe.SliceData(src), originalLen),
		fields: fields,
		cols:   cols,
	}
	return csv, nil
}

func BitIndices(bitset uint64) iter.Seq[int] {
	return func(yield func(int) bool) {
		for bitset != 0 {
			idx := bits.TrailingZeros64(bitset)
			if !yield(idx) {
				return
			}
			bitset &= bitset - 1
		}
	}
}

func appendField2(fields []Span, src []byte, start, end int, hasEscaped bool) []Span {
	// Branch on quoted field.
	var field Span
	if end-start >= 2 && src[start] == '"' && src[end-1] == '"' {
		if hasEscaped {
			field = unescapeField(src, start+1, end-1)
		} else {
			field = Span{Start: uint32(start + 1), End: uint32(end - 1)}
		}
	} else {
		field = Span{Start: uint32(start), End: uint32(end)}
	}
	return append(fields, field)
}

// unescapeField takes a quoted string with escaped quotes that we need to remove.
//
//go:noinline
func unescapeField(src []byte, start, end int) Span {
	raw := src[start:end]
	n := len(raw)
	cursor := start
	for i := 0; i < n; i++ {
		if raw[i] == '"' && i+1 < n && raw[i+1] == '"' {
			src[cursor] = '"'
			i += 1
		} else {
			src[cursor] = raw[i]
		}
		cursor += 1
	}
	return Span{Start: uint32(start), End: uint32(cursor)}
}
