//go:build goexperiment.simd

package main_test

import (
	"iter"
	"os"
	"testing"

	main "github.com/JackDalberg/csimdv"
)

func Zip[A, B any](a iter.Seq[A], b iter.Seq[B]) iter.Seq2[A, B] {
	return func(yield func(A, B) bool) {
		nextA, stopA := iter.Pull(a)
		defer stopA()

		nextB, stopB := iter.Pull(b)
		defer stopB()

		for {
			va, okA := nextA()
			vb, okB := nextB()
			if !okA || !okB || !yield(va, vb) {
				return
			}
		}
	}
}

func TestSIMDCorrectness(t *testing.T) {
	bytes, err := os.ReadFile("taxi.csv")
	if err != nil {
		t.Error(err)
	}
	csv := main.ParseCSV(bytes)
	csvSIMD := main.SIMDParseRawCSV(bytes)
	for scalar, simd := range Zip(csv.Fields(), csvSIMD.Fields()) {
		if scalar != simd {
			t.Errorf("field mismatch between scalar=%q and simd=%q", scalar, simd)
		}
	}
}

var CSVSink iter.Seq[string]

func benchmarkCSVParsing(b *testing.B, src []byte, parseFunc func([]byte) iter.Seq[string]) {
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
		parseFn func([]byte) iter.Seq[string]
	}{
		{name: "scalar", parseFn: func(src []byte) iter.Seq[string] {
			csv := main.ParseCSV(src)
			return csv.Fields()
		}},
		{name: "simd", parseFn: func(src []byte) iter.Seq[string] {
			csv := main.SIMDParseRawCSV(src)
			return csv.Fields()
		}},
	}
	for _, src := range srcs {
		for _, parseFn := range parseFns {
			b.Run(src.name+" "+parseFn.name, func(b *testing.B) {
				benchmarkCSVParsing(b, src.bytes, parseFn.parseFn)
			})
		}
	}
}
