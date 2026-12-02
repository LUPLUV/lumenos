package app

import "sort"

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// nextID returns one more than the highest id.
func nextID[T any](items []T, id func(T) int) int {
	n := 0
	for _, it := range items {
		n = max(n, id(it))
	}
	return n + 1
}
