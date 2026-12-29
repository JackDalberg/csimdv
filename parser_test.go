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
	csvSIMD := main.SIMDParseCSV(bytes)
	for scalar, simd := range Zip(csv.Fields(), csvSIMD.Fields()) {
		if scalar != simd {
			t.Errorf("field mismatch between scalar=%q and simd=%q", scalar, simd)
		}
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
