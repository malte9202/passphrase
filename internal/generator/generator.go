// Package generator creates passphrases using a cryptographically secure
// random number generator.
package generator

import (
	"crypto/rand"
	"errors"
	"fmt"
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
)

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

// Case modes.
const (
	CaseLower  = "lower"
	CaseTitle  = "title"
	CaseUpper  = "upper"
	CaseRandom = "random"
)

var fixedSeparators = map[string]string{
	SepDash:  "-",
	SepDot:   ".",
	SepUnder: "_",
	SepSpace: " ",
	SepNone:  "",
}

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
	Count          int // number of passphrases to generate
}

// DefaultOptions returns sensible defaults.
func DefaultOptions() Options {
	return Options{
		Words:     5,
		Separator: SepDash,
		Case:      CaseLower,
		Count:     5,
	}
}

// Validate checks the options against the allowed limits.
func (o Options) Validate() error {
	var errs []error
	if o.Words < MinWords || o.Words > MaxWords {
		errs = append(errs, fmt.Errorf("Anzahl Wörter muss zwischen %d und %d liegen", MinWords, MaxWords))
	}
	if o.Count < MinCount || o.Count > MaxCount {
		errs = append(errs, fmt.Errorf("Anzahl Passphrasen muss zwischen %d und %d liegen", MinCount, MaxCount))
	}
	switch o.Separator {
	case SepDash, SepDot, SepUnder, SepSpace, SepNone, SepDigit, SepSymbol:
	case SepCustom:
		if !utf8.ValidString(o.CustomSep) || utf8.RuneCountInString(o.CustomSep) > MaxSepLength {
			errs = append(errs, fmt.Errorf("eigenes Trennzeichen darf höchstens %d Zeichen lang sein", MaxSepLength))
		}
		for _, r := range o.CustomSep {
			if unicode.IsControl(r) {
				errs = append(errs, errors.New("eigenes Trennzeichen enthält Steuerzeichen"))
				break
			}
		}
		if o.AvoidAmbiguous && strings.ContainsAny(o.CustomSep, Ambiguous) {
			errs = append(errs, fmt.Errorf("eigenes Trennzeichen enthält leicht verwechselbare Zeichen (%s)", Ambiguous))
		}
	default:
		errs = append(errs, fmt.Errorf("unbekanntes Trennzeichen %q", o.Separator))
	}
	switch o.Case {
	case CaseLower, CaseTitle, CaseUpper, CaseRandom:
	default:
		errs = append(errs, fmt.Errorf("unbekannte Schreibweise %q", o.Case))
	}
	return errors.Join(errs...)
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

// Generate creates opts.Count passphrases.
func (g *Generator) Generate(opts Options) ([]string, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	words := g.Words(opts)
	if len(words) == 0 {
		return nil, errors.New("zu wenige Wörter für diese Einstellungen")
	}
	out := make([]string, 0, opts.Count)
	for range opts.Count {
		p, err := g.one(opts, words)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (g *Generator) one(opts Options, words []string) (string, error) {
	var b strings.Builder
	for i := range opts.Words {
		if i > 0 {
			sep, err := g.separator(opts)
			if err != nil {
				return "", err
			}
			b.WriteString(sep)
		}
		idx, err := g.randInt(len(words))
		if err != nil {
			return "", err
		}
		w, err := g.applyCase(words[idx], opts.Case)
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
		return fixedSeparators[opts.Separator], nil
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
// opts from a list of listSize usable words (see Generator.Words). Only randomness is counted; fixed
// transformations (e.g. upper case) add nothing.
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

// Strength gives a rough rating for an entropy value.
func Strength(bits float64) string {
	switch {
	case bits < 50:
		return "schwach"
	case bits < 65:
		return "mittel"
	case bits < 80:
		return "stark"
	default:
		return "sehr stark"
	}
}
