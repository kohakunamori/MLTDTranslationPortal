package builddata

import (
	"encoding/json"
	"os"
	"testing"
)

func TestJavascriptDateOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/javascript-dates.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Source string `json:"source"`
		Cases  []struct {
			Value string `json:"value"`
			Valid bool   `json:"valid"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.Source == "" || len(oracle.Cases) < 300 {
		t.Fatal("incomplete Date.parse oracle")
	}
	for _, sample := range oracle.Cases {
		if got := validJavascriptDate(sample.Value); got != sample.Valid {
			t.Errorf("Date.parse(%q): valid=%t, want %t (%s)", sample.Value, got, sample.Valid, oracle.Source)
		}
	}
}
