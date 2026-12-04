// Package suggest finds the name that a writer probably meant when a name
// is not known.
package suggest

import "strings"

// Closest returns the candidate that is most like the name, or the empty
// string if none is near. It finds what a writer probably meant when a name
// is not known.
func Closest(name string, candidates []string) string {
	name = strings.ToLower(name)
	best, bestDistance := "", len(name)/2+1
	for _, candidate := range candidates {
		lower := strings.ToLower(candidate)
		distance := editDistance(name, lower)
		// The start or a part of a long name is near enough.
		if len(name) >= 3 && strings.Contains(lower, name) {
			distance = min(distance, 1)
		}
		// So is the start of a long name with a typing error in it.
		if runes := []rune(lower); len(name) >= 4 && len(runes) > len([]rune(name)) {
			distance = min(distance, editDistance(name, string(runes[:len([]rune(name))]))+1)
		}
		if distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

// editDistance returns the number of letters to add, remove, or change to
// make b from a.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	previous := make([]int, len(rb)+1)
	current := make([]int, len(rb)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := range ra {
		current[0] = i + 1
		for j := range rb {
			cost := 1
			if ra[i] == rb[j] {
				cost = 0
			}
			current[j+1] = min(previous[j+1]+1, current[j]+1, previous[j]+cost)
		}
		previous, current = current, previous
	}
	return previous[len(rb)]
}
