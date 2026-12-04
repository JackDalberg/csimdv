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
	csv := ParseRawCSV(bytes, false)
	n := len(csv.records)
	log.Println(csv.records[n-1])
}
