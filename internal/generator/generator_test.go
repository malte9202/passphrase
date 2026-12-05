package generator

import (
	"math"
	"strings"
	"testing"
	"unicode"
)

func testWords() []string {
	return []string{"apfel", "birne", "kirsche", "dattel", "feige", "mango", "quitte", "zitrone"}
}

func TestDefaultOptionsValid(t *testing.T) {
	if err := DefaultOptions().Validate(); err != nil {
		t.Fatalf("default options invalid: %v", err)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*Options)
		ok   bool
	}{
		{"too few words", func(o *Options) { o.Words = MinWords - 1 }, false},
		{"too many words", func(o *Options) { o.Words = MaxWords + 1 }, false},
		{"count zero", func(o *Options) { o.Count = 0 }, false},
		{"count too high", func(o *Options) { o.Count = MaxCount + 1 }, false},
		{"bad separator", func(o *Options) { o.Separator = "x" }, false},
		{"bad case", func(o *Options) { o.Case = "x" }, false},
		{"custom ok", func(o *Options) { o.Separator, o.CustomSep = SepCustom, "+ä+" }, true},
		{"custom too long", func(o *Options) { o.Separator, o.CustomSep = SepCustom, "abcd" }, false},
		{"custom control", func(o *Options) { o.Separator, o.CustomSep = SepCustom, "\n" }, false},
		{"max words", func(o *Options) { o.Words = MaxWords }, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := DefaultOptions()
			c.mod(&o)
			err := o.Validate()
			if (err == nil) != c.ok {
				t.Fatalf("Validate() err = %v, want ok=%v", err, c.ok)
			}
		})
	}
}

func TestGenerateStructure(t *testing.T) {
	g := New(testWords())
	o := DefaultOptions()
	o.Words, o.Count, o.Separator = 4, 10, SepDot
	out, err := g.Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 10 {
		t.Fatalf("got %d passphrases, want 10", len(out))
	}
	known := map[string]bool{}
	for _, w := range testWords() {
		known[w] = true
	}
	for _, p := range out {
		parts := strings.Split(p, ".")
		if len(parts) != 4 {
			t.Fatalf("%q: got %d words, want 4", p, len(parts))
		}
		for _, w := range parts {
			if !known[w] {
				t.Fatalf("%q: unknown word %q", p, w)
			}
		}
	}
}

func TestCaseAndSuffix(t *testing.T) {
	g := New(testWords())
	o := DefaultOptions()
	o.Separator, o.Case, o.AppendDigit, o.AppendSymbol, o.Count = SepSpace, CaseUpper, true, true, 20
	out, err := g.Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range out {
		r := []rune(p)
		if !unicode.IsDigit(r[len(r)-2]) {
			t.Errorf("%q: expected digit before last char", p)
		}
		if !strings.ContainsRune(Symbols, r[len(r)-1]) {
			t.Errorf("%q: expected symbol at end", p)
		}
		words := strings.Fields(string(r[:len(r)-2]))
		for _, w := range words {
			if w != strings.ToUpper(w) {
				t.Errorf("%q: word %q not upper case", p, w)
			}
		}
	}
}

func TestTitleCase(t *testing.T) {
	g := New([]string{"äpfel"})
	o := DefaultOptions()
	o.Case, o.Count, o.Separator = CaseTitle, 1, SepNone
	out, err := g.Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Repeat("Äpfel", o.Words); out[0] != want {
		t.Fatalf("got %q, want %q", out[0], want)
	}
}

func TestRandomness(t *testing.T) {
	// With 8 words and 5 picks, 50 generated phrases should never all match.
	g := New(testWords())
	o := DefaultOptions()
	o.Count = MaxCount
	out, err := g.Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range out {
		seen[p] = true
	}
	if len(seen) < 2 {
		t.Fatal("generated passphrases are not random")
	}
}

func TestEntropy(t *testing.T) {
	o := DefaultOptions() // 5 words, dash, lower
	if got, want := Entropy(o, 8192), 65.0; math.Abs(got-want) > 1e-9 {
		t.Fatalf("Entropy = %v, want %v", got, want)
	}
	o.Case = CaseRandom
	o.Separator = SepDigit
	o.AppendDigit = true
	want := 65 + 5 + 4*math.Log2(10) + math.Log2(10)
	if got := Entropy(o, 8192); math.Abs(got-want) > 1e-9 {
		t.Fatalf("Entropy = %v, want %v", got, want)
	}
}
