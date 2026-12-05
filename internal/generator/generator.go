// Package generator creates passphrases using a cryptographically secure
// random number generator.
//
// The same algorithm is implemented in JavaScript (web/static/passgen.js)
// so that passphrases can be generated locally in the browser. Keep both
// implementations in sync; TestJSParity in internal/server checks this.
package generator

import (
	"crypto/rand"
	"errors"
	"io"
	"math"
	"math/big"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits for user supplied options.
const (
	MinWords     = 3
	MaxWords     = 12
	MinCount     = 1
	MaxCount     = 20
	MaxSepLength = 3
	MaxMinLength = 128
)

// MinLengthProbability is the smallest acceptable probability that a random
// phrase reaches the requested minimum length. Below that, rejection
// sampling would need too many attempts and lose too much entropy.
const MinLengthProbability = 0.001

// Character sets for random digits and symbols.
const (
	Digits  = "0123456789"
	Symbols = "!#$%&*+-=?@^_~"
)

// Ambiguous lists characters that are easily confused with each other
// (0/O, 1/l/I/|, !). With Options.AvoidAmbiguous none of them is produced.
const Ambiguous = "0O1lI|!"

// Reduced character sets used with Options.AvoidAmbiguous.
var (
	SafeDigits  = without(Digits, Ambiguous)
	SafeSymbols = without(Symbols, Ambiguous)
)

func without(set, remove string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(remove, r) {
			return -1
		}
		return r
	}, set)
}

// Separator modes.
const (
	SepDash   = "dash"
	SepDot    = "dot"
	SepUnder  = "underscore"
	SepSpace  = "space"
	SepNone   = "none"
	SepDigit  = "digit"
	SepSymbol = "symbol"
	SepCustom = "custom"
)

// FixedSeparators maps separator modes to their literal separator.
var FixedSeparators = map[string]string{
	SepDash:  "-",
	SepDot:   ".",
	SepUnder: "_",
	SepSpace: " ",
	SepNone:  "",
}

// Case modes.
const (
	CaseLower  = "lower"
	CaseTitle  = "title"
	CaseUpper  = "upper"
	CaseRandom = "random"
)

// Options configures passphrase generation.
type Options struct {
	Words        int    // number of words
	Separator    string // one of the Sep* constants
	CustomSep    string // used when Separator == SepCustom
	Case         string // one of the Case* constants
	AppendDigit  bool   // append a random digit
	AppendSymbol bool   // append a random symbol
	// AvoidAmbiguous prevents characters that look alike (see Ambiguous).
	AvoidAmbiguous bool
	// MinLength is the minimum length in characters (0 = no minimum).
	MinLength int
	Count     int // number of passphrases to generate
}

// DefaultOptions returns sensible defaults.
func DefaultOptions() Options {
	return Options{
		Words:     6,
		Separator: SepDash,
		Case:      CaseLower,
		Count:     5,
	}
}

// Error codes. They are translated for display by the server and the
// JavaScript client.
const (
	ErrWordsRange           = "words_range"
	ErrCountRange           = "count_range"
	ErrMinLengthRange       = "minlen_range"
	ErrSepUnknown           = "sep_unknown"
	ErrCustomTooLong        = "custom_too_long"
	ErrCustomControl        = "custom_control"
	ErrCustomAmbiguous      = "custom_ambiguous"
	ErrCaseUnknown          = "case_unknown"
	ErrNoWords              = "no_words"
	ErrMinLengthUnreachable = "minlen_unreachable"
)

// Error is a validation error identified by a code.
type Error struct {
	Code string
}

func (e *Error) Error() string { return "passphrase: " + e.Code }

// Codes returns the error codes contained in err (which may be joined).
func Codes(err error) []string {
	var out []string
	var walk func(error)
	walk = func(err error) {
		if err == nil {
			return
		}
		if e, ok := err.(*Error); ok {
			out = append(out, e.Code)
			return
		}
		if j, ok := err.(interface{ Unwrap() []error }); ok {
			for _, e := range j.Unwrap() {
				walk(e)
			}
		}
	}
	walk(err)
	return out
}

func codeErr(code string) error { return &Error{Code: code} }

// Validate checks the options against the allowed limits.
func (o Options) Validate() error {
	var errs []error
	if o.Words < MinWords || o.Words > MaxWords {
		errs = append(errs, codeErr(ErrWordsRange))
	}
	if o.Count < MinCount || o.Count > MaxCount {
		errs = append(errs, codeErr(ErrCountRange))
	}
	if o.MinLength < 0 || o.MinLength > MaxMinLength {
		errs = append(errs, codeErr(ErrMinLengthRange))
	}
	switch o.Separator {
	case SepDash, SepDot, SepUnder, SepSpace, SepNone, SepDigit, SepSymbol:
	case SepCustom:
		if !utf8.ValidString(o.CustomSep) || utf8.RuneCountInString(o.CustomSep) > MaxSepLength {
			errs = append(errs, codeErr(ErrCustomTooLong))
		}
		if strings.IndexFunc(o.CustomSep, unicode.IsControl) >= 0 {
			errs = append(errs, codeErr(ErrCustomControl))
		}
		if o.AvoidAmbiguous && strings.ContainsAny(o.CustomSep, Ambiguous) {
			errs = append(errs, codeErr(ErrCustomAmbiguous))
		}
	default:
		errs = append(errs, codeErr(ErrSepUnknown))
	}
	switch o.Case {
	case CaseLower, CaseTitle, CaseUpper, CaseRandom:
	default:
		errs = append(errs, codeErr(ErrCaseUnknown))
	}
	return errors.Join(errs...)
}

func (o Options) digits() string {
	if o.AvoidAmbiguous {
		return SafeDigits
	}
	return Digits
}

func (o Options) symbols() string {
	if o.AvoidAmbiguous {
		return SafeSymbols
	}
	return Symbols
}

// sepLength is the length in characters of one separator.
func (o Options) sepLength() int {
	switch o.Separator {
	case SepDigit, SepSymbol:
		return 1
	case SepCustom:
		return utf8.RuneCountInString(o.CustomSep)
	default:
		return utf8.RuneCountInString(FixedSeparators[o.Separator])
	}
}

// fixedLength is the length of everything except the words.
func (o Options) fixedLength() int {
	n := (o.Words - 1) * o.sepLength()
	if o.AppendDigit {
		n++
	}
	if o.AppendSymbol {
		n++
	}
	return n
}

// Generator produces passphrases from a word list.
type Generator struct {
	words []string
	rand  io.Reader
}

// New returns a Generator using crypto/rand.
func New(words []string) *Generator {
	return &Generator{words: words, rand: rand.Reader}
}

// randInt returns a uniformly distributed integer in [0, n).
func (g *Generator) randInt(n int) (int, error) {
	v, err := rand.Int(g.rand, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}

func (g *Generator) randChar(set string) (string, error) {
	i, err := g.randInt(len(set))
	if err != nil {
		return "", err
	}
	return set[i : i+1], nil
}

// Words returns the words usable with opts.
//
// With AvoidAmbiguous, digits and symbols never contain 0, 1 or !, so O, o
// and l are no longer ambiguous. The remaining confusion is a capital I next
// to a lowercase l: upper-case phrases contain no l, all other modes must
// not contain an I. Words are dropped if any of their possible spellings
// in the chosen case would break these rules.
func (g *Generator) Words(opts Options) []string {
	if !opts.AvoidAmbiguous {
		return g.words
	}
	forbidden := "01|!I"
	if opts.Case == CaseUpper {
		forbidden = "01|!l"
	}
	out := make([]string, 0, len(g.words))
	for _, w := range g.words {
		var forms []string
		switch opts.Case {
		case CaseUpper:
			forms = []string{strings.ToUpper(w)}
		case CaseTitle:
			forms = []string{title(w)}
		case CaseRandom:
			forms = []string{w, title(w)}
		default:
			forms = []string{strings.ToLower(w)}
		}
		if !strings.ContainsAny(strings.Join(forms, ""), forbidden) {
			out = append(out, w)
		}
	}
	return out
}

// Analysis describes the strength of passphrases generated with some options.
type Analysis struct {
	ListSize int     // usable words
	Bits     float64 // entropy of one passphrase in bits
	// LengthProbability is the share of phrases that reach MinLength
	// (1 without a minimum length).
	LengthProbability float64
}

// Analyze computes the entropy for opts. It returns an error if the options
// are invalid or cannot be satisfied.
func (g *Generator) Analyze(opts Options) (Analysis, error) {
	if err := opts.Validate(); err != nil {
		return Analysis{}, err
	}
	words := g.Words(opts)
	if len(words) == 0 {
		return Analysis{}, codeErr(ErrNoWords)
	}
	p := lengthProbability(words, opts.Words, opts.MinLength-opts.fixedLength())
	if p < MinLengthProbability {
		return Analysis{}, codeErr(ErrMinLengthUnreachable)
	}
	return Analysis{
		ListSize:          len(words),
		Bits:              Entropy(opts, len(words)) + math.Log2(p),
		LengthProbability: p,
	}, nil
}

// lengthProbability returns the probability that n words drawn uniformly
// from words have a total length of at least target characters.
//
// Rejecting phrases that are too short keeps the remaining ones uniformly
// distributed, so the entropy is reduced by exactly log2(probability).
func lengthProbability(words []string, n, target int) float64 {
	if target <= 0 {
		return 1
	}
	hist := map[int]float64{}
	for _, w := range words {
		hist[utf8.RuneCountInString(w)]++
	}
	total := float64(len(words))
	// dist[s] = probability that the words so far have total length s.
	dist := map[int]float64{0: 1}
	for range n {
		next := map[int]float64{}
		for s, ps := range dist {
			for l, c := range hist {
				next[s+l] += ps * c / total
			}
		}
		dist = next
	}
	var p float64
	for s, ps := range dist {
		if s >= target {
			p += ps
		}
	}
	return math.Min(p, 1)
}

// Generate creates opts.Count passphrases.
func (g *Generator) Generate(opts Options) ([]string, error) {
	if _, err := g.Analyze(opts); err != nil {
		return nil, err
	}
	words := g.Words(opts)
	target := opts.MinLength - opts.fixedLength()
	out := make([]string, 0, opts.Count)
	for range opts.Count {
		picked, err := g.pickWords(words, opts.Words, target)
		if err != nil {
			return nil, err
		}
		p, err := g.assemble(opts, picked)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// pickWords draws n words until their total length reaches target.
func (g *Generator) pickWords(words []string, n, target int) ([]string, error) {
	// Analyze guarantees a probability of at least MinLengthProbability,
	// so this limit is practically never reached.
	const maxAttempts = 100_000
	picked := make([]string, n)
	for range maxAttempts {
		length := 0
		for i := range picked {
			idx, err := g.randInt(len(words))
			if err != nil {
				return nil, err
			}
			picked[i] = words[idx]
			length += utf8.RuneCountInString(words[idx])
		}
		if length >= target {
			return picked, nil
		}
	}
	return nil, codeErr(ErrMinLengthUnreachable)
}

func (g *Generator) assemble(opts Options, words []string) (string, error) {
	var b strings.Builder
	for i, word := range words {
		if i > 0 {
			sep, err := g.separator(opts)
			if err != nil {
				return "", err
			}
			b.WriteString(sep)
		}
		w, err := g.applyCase(word, opts.Case)
		if err != nil {
			return "", err
		}
		b.WriteString(w)
	}
	if opts.AppendDigit {
		d, err := g.randChar(opts.digits())
		if err != nil {
			return "", err
		}
		b.WriteString(d)
	}
	if opts.AppendSymbol {
		s, err := g.randChar(opts.symbols())
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

func (g *Generator) separator(opts Options) (string, error) {
	switch opts.Separator {
	case SepDigit:
		return g.randChar(opts.digits())
	case SepSymbol:
		return g.randChar(opts.symbols())
	case SepCustom:
		return opts.CustomSep, nil
	default:
		return FixedSeparators[opts.Separator], nil
	}
}

func (g *Generator) applyCase(w, mode string) (string, error) {
	switch mode {
	case CaseUpper:
		return strings.ToUpper(w), nil
	case CaseTitle:
		return title(w), nil
	case CaseRandom:
		// Each word is randomly lowercase or Title case (1 bit per word).
		i, err := g.randInt(2)
		if err != nil {
			return "", err
		}
		if i == 1 {
			return title(w), nil
		}
		return w, nil
	default:
		return strings.ToLower(w), nil
	}
}

func title(w string) string {
	r, size := utf8.DecodeRuneInString(w)
	if r == utf8.RuneError {
		return w
	}
	return string(unicode.ToUpper(r)) + w[size:]
}

// Entropy returns the entropy in bits of a single passphrase generated with
// opts from a list of listSize usable words (see Generator.Words), not
// counting a minimum length (see Generator.Analyze). Only randomness is
// counted; fixed transformations (e.g. upper case) add nothing.
func Entropy(opts Options, listSize int) float64 {
	bits := float64(opts.Words) * math.Log2(float64(listSize))
	seps := float64(opts.Words - 1)
	switch opts.Separator {
	case SepDigit:
		bits += seps * math.Log2(float64(len(opts.digits())))
	case SepSymbol:
		bits += seps * math.Log2(float64(len(opts.symbols())))
	}
	if opts.Case == CaseRandom {
		bits += float64(opts.Words)
	}
	if opts.AppendDigit {
		bits += math.Log2(float64(len(opts.digits())))
	}
	if opts.AppendSymbol {
		bits += math.Log2(float64(len(opts.symbols())))
	}
	return bits
}

// Strength ratings.
const (
	StrengthWeak       = "weak"
	StrengthMedium     = "medium"
	StrengthStrong     = "strong"
	StrengthVeryStrong = "very_strong"
)

// Strength gives a rough rating for an entropy value.
func Strength(bits float64) string {
	switch {
	case bits < 50:
		return StrengthWeak
	case bits < 65:
		return StrengthMedium
	case bits < 80:
		return StrengthStrong
	default:
		return StrengthVeryStrong
	}
}

// GuessesPerSecond is the attacker model for CrackSeconds: a well-equipped
// offline attack against a fast hash.
const GuessesPerSecond = 1e12

// CrackSeconds returns the average time in seconds to guess a passphrase
// with the given entropy (half the search space) at GuessesPerSecond.
func CrackSeconds(bits float64) float64 {
	return math.Exp2(bits-1) / GuessesPerSecond
}
