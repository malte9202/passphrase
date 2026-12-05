package wordlists

import "testing"

func TestAll(t *testing.T) {
	lists, err := All()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lists {
		if len(l.Words) != 7776 {
			t.Errorf("%s: %d words, want 7776", l.ID, len(l.Words))
		}
	}
}
