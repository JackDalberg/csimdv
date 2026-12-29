package main

import (
	"log"
	"os"
)

func main() {
	bytes, err := os.ReadFile("taxi.csv")
	if err != nil {
		log.Fatal(err)
	}
	csv := ParseRawCSV(bytes)
	csvSIMD := SIMDParseRawCSV(bytes)
	n := len(csv.Records)
	log.Println(csv.Records[n-1])

	log.Println(csvSIMD.Records[n-1])
}
