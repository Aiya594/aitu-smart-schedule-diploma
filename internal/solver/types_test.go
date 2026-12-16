package solver

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestProblemJSONRoundTrip(t *testing.T) {
	input, err := os.ReadFile("../../testdata/problem.json")
	if err != nil {
		t.Fatal(err)
	}

	var problem Problem
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&problem); err != nil {
		t.Fatal(err)
	}
	output, err := json.Marshal(problem)
	if err != nil {
		t.Fatal(err)
	}

	// Compare the JSON values directly so a dropped field cannot pass unnoticed.
	var before, after any
	if err := json.Unmarshal(input, &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(output, &after); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("problem changed during JSON round-trip:\ninput: %s\noutput: %s", input, output)
	}
}
