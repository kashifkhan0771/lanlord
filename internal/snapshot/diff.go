package snapshot

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
)

// Diff compares two states of the same capability. It flattens both into
// lines like "mode = blocklist" and "entries: aa:bb:cc:dd:ee:ff", then
// returns the lines only in before and only in after. Lists are compared
// as sets, because routers do not keep their order reliably.
// It works for any capability without knowing its shape.
func Diff(before, after any) (onlyBefore, onlyAfter []string, err error) {
	b, err := flatten(before)
	if err != nil {
		return nil, nil, err
	}
	a, err := flatten(after)
	if err != nil {
		return nil, nil, err
	}
	for _, l := range b {
		if !slices.Contains(a, l) {
			onlyBefore = append(onlyBefore, l)
		}
	}
	for _, l := range a {
		if !slices.Contains(b, l) {
			onlyAfter = append(onlyAfter, l)
		}
	}
	if onlyBefore == nil {
		onlyBefore = []string{}
	}
	if onlyAfter == nil {
		onlyAfter = []string{}
	}
	return onlyBefore, onlyAfter, nil
}

// flatten turns any JSON-able value into sorted, unique lines.
func flatten(v any) ([]string, error) {
	var raw []byte
	switch x := v.(type) {
	case json.RawMessage:
		raw = x
	default:
		var err error
		if raw, err = json.Marshal(v); err != nil {
			return nil, err
		}
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	walk("", generic, seen)
	out := make([]string, 0, len(seen))
	for l := range seen {
		out = append(out, l)
	}
	sort.Strings(out)
	return out, nil
}

func walk(path string, v any, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return
		}
		for k, child := range x {
			p := k
			if path != "" {
				p = path + "." + k
			}
			walk(p, child, out)
		}
	case []any:
		for _, child := range x {
			// Scalars in a list become "path: value"; objects keep their
			// fields, so two blocks with different "until" still differ.
			if m, ok := child.(map[string]any); ok {
				b, _ := json.Marshal(m)
				out[label(path)+": "+string(b)] = true
			} else {
				out[label(path)+": "+fmt.Sprint(child)] = true
			}
		}
	case nil:
		// Missing and empty are the same to the user.
	default:
		out[label(path)+" = "+fmt.Sprint(x)] = true
	}
}

func label(path string) string {
	if path == "" {
		return "entry"
	}
	return path
}
