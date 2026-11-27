package character

import (
	"cmp"
	"errors"
	"strings"
	"unicode"
)

var ErrNotFound = errors.New("not found")

// AmbiguousError lists every candidate a query matched.
type AmbiguousError struct{ Matches []string }

func (e *AmbiguousError) Error() string {
	return "ambiguous, matches:\n    " + strings.Join(e.Matches, "\n    ")
}

// Lookup returns the index of an exact case-insensitive match, else of the
// only substring match.
func Lookup[T any](items []T, name func(T) string, query string) (int, error) {
	query = strings.ToLower(query)
	found := -1
	var matches []string
	for i, it := range items {
		n := name(it)
		lower := strings.ToLower(n)
		if lower == query {
			return i, nil
		}
		if strings.Contains(lower, query) {
			found = i
			matches = append(matches, n)
		}
	}
	switch len(matches) {
	case 0:
		return -1, ErrNotFound
	case 1:
		return found, nil
	}
	return -1, &AmbiguousError{matches}
}

// NaturalCompare orders case-insensitively, treating digit runs as numbers
// so "2 Bolts" sorts before "20 Bolts" and "10th" after "9th".
func NaturalCompare(a, b string) int {
	ar, br := []rune(a), []rune(b)
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		if unicode.IsDigit(ar[i]) && unicode.IsDigit(br[j]) {
			si, sj := i, j
			for i < len(ar) && unicode.IsDigit(ar[i]) {
				i++
			}
			for j < len(br) && unicode.IsDigit(br[j]) {
				j++
			}
			na := strings.TrimLeft(string(ar[si:i]), "0")
			nb := strings.TrimLeft(string(br[sj:j]), "0")
			if c := cmp.Or(cmp.Compare(len(na), len(nb)), strings.Compare(na, nb)); c != 0 {
				return c
			}
			continue
		}
		if c := cmp.Compare(unicode.ToLower(ar[i]), unicode.ToLower(br[j])); c != 0 {
			return c
		}
		i, j = i+1, j+1
	}
	return cmp.Or(cmp.Compare(len(ar)-i, len(br)-j), strings.Compare(a, b))
}
