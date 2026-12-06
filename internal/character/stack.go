package character

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var stackRe = regexp.MustCompile(`^(\d+)\s+(.+)$`)

// splitStack reads a leading count: "7 Javelins" is 7, "Javelins"; no count is 0.
func splitStack(item string) (n int, name string) {
	if m := stackRe.FindStringSubmatch(item); m != nil {
		n, _ = strconv.Atoi(m[1])
		return n, m[2]
	}
	return 0, item
}

// moveItems moves n of the item matching query from one list to another; n 0 moves all.
func moveItems(from, to *[]string, query string, n int) (string, error) {
	i, err := Lookup(*from, stackKey, stackKey(query))
	if err != nil {
		return "", fmt.Errorf("item %q: %w", query, err)
	}
	have, name := splitStack((*from)[i])
	switch {
	case n < 0:
		return "", fmt.Errorf("bad count %d", n)
	case have == 0 && n > 1:
		return "", fmt.Errorf("%s has no count", name)
	case n > have && have > 0:
		return "", fmt.Errorf("only %d %s", have, name)
	}
	if have == 0 || n == 0 || n == have {
		item := (*from)[i]
		*from = slices.Delete(*from, i, i+1)
		if to != nil {
			stack(to, item)
		}
		return item, nil
	}
	(*from)[i] = stackItem(have-n, name)
	moved := stackItem(n, name)
	if to != nil {
		stack(to, moved)
	}
	return moved, nil
}

// stack adds item to list, merging with an entry of the same name; a plain entry counts as 1.
func stack(list *[]string, item string) {
	n, name := splitStack(item)
	for i, e := range *list {
		en, ename := splitStack(e)
		if stackKey(ename) != stackKey(name) {
			continue
		}
		(*list)[i] = stackItem(max(en, 1)+max(n, 1), ename)
		return
	}
	if n > 0 {
		item = stackItem(n, name)
	}
	*list = append(*list, item)
}

// stackItem is "n name" with the item's noun in singular for 1 and plural otherwise.
func stackItem(n int, name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return strconv.Itoa(n)
	}
	h := len(words) - 1
	for i, w := range words {
		if i > 0 && strings.EqualFold(w, "of") {
			h = i - 1
			break
		}
	}
	if n == 1 {
		words[h] = singular(words[h])
	} else {
		words[h] = plural(words[h])
	}
	return fmt.Sprintf("%d %s", n, strings.Join(words, " "))
}

func singular(w string) string {
	l := strings.ToLower(w)
	switch {
	case strings.HasSuffix(l, "ies") && len(w) > 3:
		return w[:len(w)-3] + "y"
	case hasAnySuffix(l, "ches", "shes", "sses"):
		return w[:len(w)-2]
	case strings.HasSuffix(l, "s") && !strings.HasSuffix(l, "ss"):
		return w[:len(w)-1]
	}
	return w
}

func plural(w string) string {
	w = singular(w)
	l := strings.ToLower(w)
	switch {
	case hasAnySuffix(l, "s", "x", "ch", "sh"):
		return w + "es"
	case strings.HasSuffix(l, "y") && len(l) > 1 && !strings.ContainsRune("aeiou", rune(l[len(l)-2])):
		return w[:len(w)-1] + "ies"
	}
	return w + "s"
}

func hasAnySuffix(s string, suffixes ...string) bool {
	return slices.ContainsFunc(suffixes, func(x string) bool { return strings.HasSuffix(s, x) })
}

// stackKey lowercases and drops plural endings per word, so "Arrow" and "Arrows" match.
func stackKey(item string) string {
	words := strings.Fields(strings.ToLower(item))
	for i, w := range words {
		w = strings.TrimSuffix(w, "s")
		words[i] = strings.TrimSuffix(w, "e")
	}
	return strings.Join(words, " ")
}

// Throw marks n of an equipped or carried item thrown or used; n 0 means all.
func (c *Character) Throw(query string, n int) (string, error) {
	item, err := moveItems(&c.Inventory, &c.Thrown, query, n)
	if errors.Is(err, ErrNotFound) {
		item, err = moveItems(&c.Equipped, &c.Thrown, query, n)
	}
	return item, err
}

// Pickup returns n of a thrown item to the inventory; n 0 means all.
func (c *Character) Pickup(query string, n int) (string, error) {
	return moveItems(&c.Thrown, &c.Inventory, query, n)
}

// Lose removes n of a thrown item for good; n 0 means all.
func (c *Character) Lose(query string, n int) (string, error) {
	return moveItems(&c.Thrown, nil, query, n)
}

// Add puts item in the inventory, merging a counted item into an existing stack.
func (c *Character) Add(item string) { stack(&c.Inventory, item) }

// Remove deletes n of an item from the inventory, equipped, or thrown items, in that order; n 0 means all.
func (c *Character) Remove(query string, n int) (string, error) {
	for _, l := range []*[]string{&c.Inventory, &c.Equipped, &c.Thrown} {
		item, err := moveItems(l, nil, query, n)
		if !errors.Is(err, ErrNotFound) {
			return item, err
		}
	}
	return "", fmt.Errorf("item %q: %w", query, ErrNotFound)
}
