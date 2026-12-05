// Package wordlists embeds the word lists used for passphrase generation.
package wordlists

import (
	"bufio"
	"embed"
	"fmt"
	"strings"
)

//go:embed *.txt
var files embed.FS

// List is a named word list.
type List struct {
	ID    string   // short identifier, e.g. "de"
	Name  string   // human readable name
	Words []string // unique words
}

// Load reads the embedded word list with the given file stem (e.g. "de").
func Load(id, name string) (*List, error) {
	data, err := files.ReadFile(id + ".txt")
	if err != nil {
		return nil, fmt.Errorf("wordlist %q: %w", id, err)
	}
	seen := make(map[string]struct{})
	var words []string
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	for sc.Scan() {
		w := strings.TrimSpace(sc.Text())
		if w == "" {
			continue
		}
		if !isLowerASCII(w) {
			// The JavaScript generator relies on this: case mapping and
			// length are then identical in Go and JavaScript.
			return nil, fmt.Errorf("wordlist %q: %q is not lowercase a-z or -", id, w)
		}
		if _, dup := seen[w]; dup {
			continue // duplicates would silently reduce entropy
		}
		seen[w] = struct{}{}
		words = append(words, w)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(words) < 1024 {
		return nil, fmt.Errorf("wordlist %q too small: %d words", id, len(words))
	}
	return &List{ID: id, Name: name, Words: words}, nil
}

// isLowerASCII reports whether w consists of a-z and hyphens only.
func isLowerASCII(w string) bool {
	for i := 0; i < len(w); i++ {
		if (w[i] < 'a' || w[i] > 'z') && w[i] != '-' {
			return false
		}
	}
	return true
}

// All loads all built-in word lists in display order.
func All() ([]*List, error) {
	defs := []struct{ id, name string }{
		{"de", "Deutsch (dys2p)"},
		{"en", "English (EFF)"},
	}
	out := make([]*List, 0, len(defs))
	for _, d := range defs {
		l, err := Load(d.id, d.name)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}
