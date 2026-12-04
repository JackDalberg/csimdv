//go:build goexperiment.simd

package main

import (
	"simd/archsimd"
)

const (
	Other   uint8 = iota
	Comma         // 0x2C
	DQuote        // 0x22
	NewLine       // 0x0A | 0x0D
)

var (
	LoLookup [16]uint8
	HiLookup [16]uint8
)

func init() {
	LoLookup[0x2] = DQuote
	LoLookup[0xA] = NewLine
	LoLookup[0xC] = Comma
	LoLookup[0xD] = NewLine

	HiLookup[0x0] = NewLine
	HiLookup[0x2] = Comma | DQuote
}

type simdParser struct {
	src []byte
}

func SIMDParseRawCSV(src []byte, hasHeader bool) *CSV {
	csv := &CSV{}
	p := simdParser{src: src}
	allRecords := p.parseAllRecords()
	if hasHeader {
		csv.header = allRecords[0]
		allRecords = allRecords[1:]
	}
	csv.records = allRecords
	return csv
}

func (p *simdParser) parseAllRecords() [][]string {
	_ = p.classifyBytes()
	return nil
}

func (p *simdParser) classifyBytes() []byte {
	classifiedBytes := make([]byte, len(p.src))

	loLut := archsimd.LoadUint8x16(LoLookup[:16])
	hiLut := archsimd.LoadUint8x16(HiLookup[:16])
	mask := archsimd.BroadcastUint8x16(0xF)

	i := 0
	for ; i+16 < len(p.src); i += 16 {
		input := archsimd.LoadUint8x16(p.src[i : i+16])
		loNibbles := input.And(mask)
		shifted := input.ReshapeToUint16s().ShiftAllRight(4).And(archsimd.BroadcastUint16x8(0xF)).ReshapeToUint8s()
		hiNibbles := shifted.And(mask)

		loResult := loLut.Permute(loNibbles)
		hiResult := hiLut.Permute(hiNibbles)

		loResult.And(hiResult).Store(classifiedBytes[i : i+16])
	}
	for ; i < len(p.src); i++ {
		loResult := LoLookup[p.src[i]&0xF]
		hiResult := HiLookup[(p.src[i]>>4)&0xF]
		classifiedBytes[i] = hiResult & loResult
	}
	return classifiedBytes
}
