package gosym

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRegressionCorpus(t *testing.T) {
	b, err := os.ReadFile("testdata/regressions.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct{ Input, Operation, Expected string }
	if err = json.Unmarshal(b, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		t.Run(f.Input, func(t *testing.T) {
			c := New()
			e := c.MustParse(f.Input)
			var err error
			switch f.Operation {
			case "expand":
				e, err = c.Expand(e, 10000)
			case "diff":
				e, err = c.Diff(e, c.Symbol("x"))
			case "simplify":
			default:
				t.Fatal("unknown operation")
			}
			if err != nil || !e.Equal(c.MustParse(f.Expected)) {
				t.Fatal(e, err)
			}
		})
	}
}
