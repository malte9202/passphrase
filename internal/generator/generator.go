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

// Symbols that may be appended to a passphrase.
const Symbols = "!#$%&*+-=?@^_~"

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
	Count        int    // number of passphrases to generate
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

// Generate creates opts.Count passphrases.
func (g *Generator) Generate(opts Options) ([]string, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	out := make([]string, 0, opts.Count)
	for range opts.Count {
		p, err := g.one(opts)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (g *Generator) one(opts Options) (string, error) {
	var b strings.Builder
	for i := range opts.Words {
		if i > 0 {
			sep, err := g.separator(opts)
			if err != nil {
				return "", err
			}
			b.WriteString(sep)
		}
		idx, err := g.randInt(len(g.words))
		if err != nil {
			return "", err
		}
		w, err := g.applyCase(g.words[idx], opts.Case)
		if err != nil {
			return "", err
		}
		b.WriteString(w)
	}
	if opts.AppendDigit {
		d, err := g.randChar("0123456789")
		if err != nil {
			return "", err
		}
		b.WriteString(d)
	}
	if opts.AppendSymbol {
		s, err := g.randChar(Symbols)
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
		return g.randChar("0123456789")
	case SepSymbol:
		return g.randChar(Symbols)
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
// opts from a list of listSize words. Only randomness is counted; fixed
// transformations (e.g. upper case) add nothing.
func Entropy(opts Options, listSize int) float64 {
	bits := float64(opts.Words) * math.Log2(float64(listSize))
	seps := float64(opts.Words - 1)
	switch opts.Separator {
	case SepDigit:
		bits += seps * math.Log2(10)
	case SepSymbol:
		bits += seps * math.Log2(float64(len(Symbols)))
	}
	if opts.Case == CaseRandom {
		bits += float64(opts.Words)
	}
	if opts.AppendDigit {
		bits += math.Log2(10)
	}
	if opts.AppendSymbol {
		bits += math.Log2(float64(len(Symbols)))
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
