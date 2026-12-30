//go:build goexperiment.simd

package main_test

import (
	"bytes"
	"encoding/csv"
	"iter"
	"os"
	"testing"

	main "github.com/JackDalberg/csimdv"
)

func Zip[A, B any](t *testing.T, a iter.Seq[A], b iter.Seq[B]) iter.Seq2[A, B] {
	return func(yield func(A, B) bool) {
		nextA, stopA := iter.Pull(a)
		defer stopA()

		nextB, stopB := iter.Pull(b)
		defer stopB()

		for {
			va, okA := nextA()
			vb, okB := nextB()
			if okA != okB {
				t.Fatalf("iterators have uneven length")
			}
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
	reference := main.ParseCSV
	table := []struct {
		name      string
		parseFunc func([]byte) main.CSV
	}{
		{name: "simd", parseFunc: main.SIMDParseCSV},
		{name: "simd-fused", parseFunc: func(src []byte) main.CSV {
			csv, _ := main.SIMDFusedParseCSV(src)
			return csv
		}},
	}
	for _, tt := range table {
		t.Run(tt.name, func(t *testing.T) {
			ref := reference(bytes)
			other := tt.parseFunc(bytes)
			for expected, got := range Zip(t, ref.Fields(), other.Fields()) {
				if expected != got {
					t.Errorf("field mismatch: expected=%q, got=%q", expected, got)
				}
			}
		})
	}
}

var CSVSink main.CSV

func benchmarkCSVParsing(b *testing.B, src []byte, parseFunc func([]byte) main.CSV) {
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
		parseFn func([]byte) main.CSV
	}{
		{name: "simd", parseFn: main.SIMDParseCSV},
		{name: "simd-fused", parseFn: func(src []byte) main.CSV {
			csv, _ := main.SIMDFusedParseCSV(src)
			return csv
		}},
		{name: "scalar", parseFn: main.ParseCSV},
	}
	for _, src := range srcs {
		for _, parseFn := range parseFns {
			b.Run(src.name+" "+parseFn.name, func(b *testing.B) {
				benchmarkCSVParsing(b, src.bytes, parseFn.parseFn)
			})
		}
	}
}

var RecordsSink [][]string

func benchmarkStdlibCSVParsing(b *testing.B, src []byte, parseFunc func([]byte) ([][]string, error)) {
	for b.Loop() {
		RecordsSink, _ = parseFunc(src)
	}
}

func BenchmarkStdlibCSVParsing(b *testing.B) {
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
		parseFn func([]byte) ([][]string, error)
	}{
		{name: "simd", parseFn: func(src []byte) ([][]string, error) {
			csv := main.SIMDParseCSV(src)
			return csv.ReadAll()
		}},
		{name: "simd-fused", parseFn: func(src []byte) ([][]string, error) {
			csv, _ := main.SIMDFusedParseCSV(src)
			return csv.ReadAll()
		}},
		{name: "scalar", parseFn: func(src []byte) ([][]string, error) {
			csv := main.ParseCSV(src)
			return csv.ReadAll()
		}},
		{name: "stdlib", parseFn: func(src []byte) ([][]string, error) {
			r := bytes.NewReader(src)
			csvReader := csv.NewReader(r)
			return csvReader.ReadAll()
		}},
	}
	for _, src := range srcs {
		for _, parseFn := range parseFns {
			b.Run(src.name+" "+parseFn.name, func(b *testing.B) {
				benchmarkStdlibCSVParsing(b, src.bytes, parseFn.parseFn)
			})
		}
	}
}
