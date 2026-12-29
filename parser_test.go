//go:build goexperiment.simd

package main_test

import (
	"os"
	"testing"

	main "github.com/JackDalberg/csimdv"
)

func TestSIMDCorrectness(t *testing.T) {
	bytes, err := os.ReadFile("taxi.csv")
	if err != nil {
		t.Error(err)
	}
	csv := main.ParseRawCSV(bytes)
	csvSIMD := main.SIMDParseRawCSV(bytes)
	if len(csv.Records) != len(csvSIMD.Records) {
		t.Fatalf("different amount of csv records for scalar=%d, simd=%d", len(csv.Records), len(csvSIMD.Records))
	}
	for i := range len(csv.Records) {
		r, rSIMD := csv.Records[i], csvSIMD.Records[i]
		if len(r) != len(rSIMD) {
			t.Errorf("csv record %d has different length for scalar=%d, simd=%d", i, len(r), len(rSIMD))
			continue
		}
		for j := range len(r) {
			if r[j] != rSIMD[j] {
				t.Errorf("csv record %d has field %d mismatch for scalar=%q, simd=%q", i, j, r[j], rSIMD[j])
			}
		}
	}
}

var CSVSink *main.CSV

func benchmarkCSVParsing(b *testing.B, src []byte, parseFunc func([]byte) *main.CSV) {
	for b.Loop() {
		CSVSink = parseFunc(src)
	}
}

func BenchmarkCSVParsing(b *testing.B) {
	taxi, err := os.ReadFile("taxi.csv")
	if err != nil {
		b.Fatal(err)
	}
	million, err := os.ReadFile("majestic_million.csv")
	if err != nil {
		b.Fatal(err)
	}
	srcs := []struct {
		name  string
		bytes []byte
	}{
		{name: "taxi", bytes: taxi},
		{name: "majestic_million", bytes: million},
	}
	parseFns := []struct {
		name    string
		parseFn func([]byte) *main.CSV
	}{
		{name: "scalar", parseFn: main.ParseRawCSV},
		{name: "simd", parseFn: main.SIMDParseRawCSV},
	}
	for _, src := range srcs {
		for _, parseFn := range parseFns {
			b.Run(src.name+" "+parseFn.name, func(b *testing.B) {
				benchmarkCSVParsing(b, src.bytes, parseFn.parseFn)
			})
		}
	}
}
