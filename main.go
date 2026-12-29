package main

import (
	"fmt"
	"log"
	"os"
)

func main() {
	bytes, err := os.ReadFile("taxi.csv")
	if err != nil {
		log.Fatal(err)
	}
	csv := ParseCSV(bytes)
	// csvSIMD := SIMDParseRawCSV(bytes)
	_ = len(csv.fields)
	log.Println(csv.Field(0, 0))

	for field := range csv.Fields() {
		fmt.Printf("%q\n", field)
	}

	// log.Println(csvSIMD.Records[n-1])
}
