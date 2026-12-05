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
	o := DefaultOptions() // dash, lower
	o.Words = 5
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

func TestAvoidAmbiguousCharsets(t *testing.T) {
	for _, set := range []string{SafeDigits, SafeSymbols} {
		if strings.ContainsAny(set, Ambiguous) {
			t.Errorf("safe set %q contains ambiguous characters", set)
		}
	}
	if SafeDigits != "23456789" {
		t.Errorf("SafeDigits = %q", SafeDigits)
	}
}

func TestAvoidAmbiguousWords(t *testing.T) {
	g := New([]string{"igel", "insel", "lampe", "oper", "mond", "haus", "kilo"})
	cases := map[string][]string{
		CaseLower:  {"igel", "insel", "lampe", "oper", "mond", "haus", "kilo"},
		CaseTitle:  {"lampe", "oper", "mond", "haus", "kilo"},
		CaseRandom: {"lampe", "oper", "mond", "haus", "kilo"},
		CaseUpper:  {"igel", "insel", "lampe", "oper", "mond", "haus", "kilo"},
	}
	for c, want := range cases {
		o := DefaultOptions()
		o.Case, o.AvoidAmbiguous = c, true
		if got := g.Words(o); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: Words = %v, want %v", c, got, want)
		}
	}
	// Words containing ambiguous characters themselves are always dropped.
	g = New([]string{"r2d2", "c3po", "b1ld", "neun"})
	o := DefaultOptions()
	o.AvoidAmbiguous = true
	if got := g.Words(o); strings.Join(got, ",") != "r2d2,c3po,neun" {
		t.Errorf("Words = %v", got)
	}
}

func TestAvoidAmbiguousGenerate(t *testing.T) {
	g := New([]string{"igel", "lampe", "mond", "haus"})
	for _, c := range []string{CaseLower, CaseTitle, CaseUpper, CaseRandom} {
		for _, sep := range []string{SepDigit, SepSymbol} {
			o := Options{Words: 6, Separator: sep, Case: c, AppendDigit: true, AppendSymbol: true, AvoidAmbiguous: true, Count: MaxCount}
			out, err := g.Generate(o)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range out {
				if strings.ContainsAny(p, "01|!") || (strings.Contains(p, "I") && strings.Contains(p, "l")) {
					t.Errorf("%s/%s: %q contains ambiguous characters", c, sep, p)
				}
			}
		}
	}
}

func TestAvoidAmbiguousCustomSep(t *testing.T) {
	o := DefaultOptions()
	o.Separator, o.CustomSep, o.AvoidAmbiguous = SepCustom, "|", true
	if o.Validate() == nil {
		t.Fatal("ambiguous custom separator accepted")
	}
	o.AvoidAmbiguous = false
	if err := o.Validate(); err != nil {
		t.Fatalf("custom separator rejected without option: %v", err)
	}
}

func TestEntropyAvoidAmbiguous(t *testing.T) {
	o := DefaultOptions()
	o.Words, o.AvoidAmbiguous, o.AppendDigit, o.AppendSymbol = 5, true, true, true
	want := 5*13 + math.Log2(8) + math.Log2(float64(len(Symbols)-1))
	if got := Entropy(o, 8192); math.Abs(got-want) > 1e-9 {
		t.Fatalf("Entropy = %v, want %v", got, want)
	}
}

func TestLengthProbabilityBruteForce(t *testing.T) {
	words := []string{"ab", "abc", "abcd", "abcdefg", "xy"}
	for target := 0; target <= 22; target++ {
		hits, total := 0, 0
		for _, a := range words {
			for _, b := range words {
				for _, c := range words {
					total++
					if len(a)+len(b)+len(c) >= target {
						hits++
					}
				}
			}
		}
		want := float64(hits) / float64(total)
		if got := lengthProbability(words, 3, target); math.Abs(got-want) > 1e-12 {
			t.Errorf("target %d: got %v, want %v", target, got, want)
		}
	}
}

func TestMinLength(t *testing.T) {
	g := New([]string{"ab", "abc", "abcd", "abcdefghij"})
	o := DefaultOptions() // dash => 4 separator chars with 5 words
	o.Words = 5
	o.MinLength, o.Count, o.AppendDigit = 30, MaxCount, true
	out, err := g.Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range out {
		if len([]rune(p)) < 30 {
			t.Errorf("%q shorter than 30", p)
		}
	}
	a, err := g.Analyze(o)
	if err != nil {
		t.Fatal(err)
	}
	base := Entropy(o, 4)
	if a.LengthProbability >= 1 || a.Bits >= base || math.Abs(a.Bits-(base+math.Log2(a.LengthProbability))) > 1e-9 {
		t.Errorf("analysis %+v, base %v", a, base)
	}
	// Without a minimum the full entropy remains.
	o.MinLength = 0
	if a, _ := g.Analyze(o); a.Bits != base || a.LengthProbability != 1 {
		t.Errorf("analysis without minimum: %+v", a)
	}
}

func TestMinLengthUnreachable(t *testing.T) {
	g := New([]string{"ab", "abc"})
	o := DefaultOptions()
	o.MinLength = 100
	_, err := g.Generate(o)
	if codes := Codes(err); len(codes) != 1 || codes[0] != ErrMinLengthUnreachable {
		t.Fatalf("err = %v, codes %v", err, codes)
	}
}

func TestCodes(t *testing.T) {
	o := DefaultOptions()
	o.Words, o.Case = 99, "x"
	got := strings.Join(Codes(o.Validate()), ",")
	if got != ErrWordsRange+","+ErrCaseUnknown {
		t.Fatalf("Codes = %s", got)
	}
}

func TestCrackSeconds(t *testing.T) {
	if got := CrackSeconds(41); math.Abs(got-math.Exp2(40)/1e12) > 1e-9 {
		t.Fatalf("CrackSeconds(41) = %v", got)
	}
}
