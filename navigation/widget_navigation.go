package navigation

import (
	"reflect"

	txpycompat "github.com/chhongzh/go-textual/internal/pycompat"
)

// widget_navigation.go is a faithful Go port of textual/_widget_navigation.py.
//
// These utilities concern themselves with selections where not all options are
// available; otherwise it would be enough to increment/decrement the index and
// use the operator % to implement wrapping.

// Direction determines navigation direction (Python's Direction type alias,
// Literal[-1, 1]).
//
// In a vertical setting, 1 points down and -1 points up. In a horizontal
// setting, 1 points right and -1 points left.
type Direction int

// Navigation directions.
const (
	DirectionBackward Direction = -1
	DirectionForward  Direction = 1
)

// Named aliases for the two directions.
const (
	DirectionUp    = DirectionBackward
	DirectionLeft  = DirectionBackward
	DirectionDown  = DirectionForward
	DirectionRight = DirectionForward
)

// Disableable is implemented by non-widgets that have an enabled/disabled
// status (Python's Disableable protocol). Values passed to the navigation
// helpers need not implement it: a `Disabled` bool field or `IsDisabled()` /
// `Disabled()` method is also recognised.
type Disableable interface {
	IsDisabled() bool
}

// CandidateDisabled reports whether a candidate is disabled (Python's
// `candidate.disabled` attribute lookup).
func CandidateDisabled(candidate any) bool {
	if candidate == nil {
		return false
	}
	if value, ok := candidate.(interface{ IsDisabled() bool }); ok {
		return value.IsDisabled()
	}
	if value, ok := candidate.(interface{ Disabled() bool }); ok {
		return value.Disabled()
	}
	rv := reflect.ValueOf(candidate)
	for rv.IsValid() && (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) {
		if rv.IsNil() {
			return false
		}
		rv = rv.Elem()
	}
	if rv.IsValid() && rv.Kind() == reflect.Struct {
		if field := rv.FieldByName("Disabled"); field.IsValid() && field.Kind() == reflect.Bool {
			return field.Bool()
		}
		if field := rv.FieldByName("disabled"); field.IsValid() && field.Kind() == reflect.Bool {
			return field.Bool()
		}
	}
	return false
}

// pyModInt computes Python's modulo a % b (the result has the sign of b).
func pyModInt(a, b int) int {
	result := a % b
	if result != 0 && (result < 0) != (b < 0) {
		result += b
	}
	return result
}

// GetDirectedDistance computes the distance going from start to index in the
// given direction (Python's get_directed_distance).
//
// Starting at start, this is the number of steps you need to take in the
// given direction to reach index, assuming there is wrapping at 0 and wrapAt.
// This is also the smallest non-negative integer solution d to
// (start + d * direction) % wrapAt == index.
func GetDirectedDistance(index int, start int, direction Direction, wrapAt int) int {
	return pyModInt(int(direction)*(index-start), wrapAt)
}

// FindFirstEnabled finds the first enabled candidate in a sequence of
// possibly-disabled objects (Python's find_first_enabled).
//
// It returns a pointer to the index of the first enabled candidate, or nil if
// none were available.
func FindFirstEnabled[T any](candidates []T) *int {
	for index, candidate := range candidates {
		if !CandidateDisabled(candidate) {
			result := index
			return &result
		}
	}
	return nil
}

// FindLastEnabled finds the last enabled candidate in a sequence of
// possibly-disabled objects (Python's find_last_enabled).
//
// It returns a pointer to the index of the last enabled candidate, or nil if
// none were available.
func FindLastEnabled[T any](candidates []T) *int {
	for index := len(candidates) - 1; index >= 0; index-- {
		if !CandidateDisabled(candidates[index]) {
			result := index
			return &result
		}
	}
	return nil
}

// firstOrLastEnabled returns the first enabled candidate when direction is
// forward, or the last enabled candidate when it is backward.
func firstOrLastEnabled[T any](candidates []T, direction Direction) *int {
	if len(candidates) == 0 {
		return nil
	}
	if direction == DirectionForward {
		return FindFirstEnabled(candidates)
	}
	return FindLastEnabled(candidates)
}

// FindNextEnabled finds the next enabled object if we're currently at the
// given anchor (Python's find_next_enabled).
//
// The definition of "next" depends on the given direction and this function
// wraps around the ends of the sequence of candidates. anchor may be nil to
// start from the beginning (direction 1) or end (direction -1).
//
// It returns the index of the next enabled object. If none are available, it
// returns the anchor (or nil if the anchor was nil and there are no
// candidates).
func FindNextEnabled[T any](candidates []T, anchor *int, direction Direction) *int {
	if anchor == nil {
		return firstOrLastEnabled(candidates, direction)
	}
	for index, candidate := range txpycompat.LoopFromIndex(candidates, *anchor, int(direction), true) {
		if !CandidateDisabled(candidate) {
			result := index
			return &result
		}
	}
	result := *anchor
	return &result
}

// FindNextEnabledNoWrap finds the next enabled object starting from the given
// anchor without wrapping (Python's find_next_enabled_no_wrap).
//
// withAnchor indicates whether to consider the anchor itself.
//
// It returns the index of the next enabled object, or nil if none are
// available.
func FindNextEnabledNoWrap[T any](candidates []T, anchor *int, direction Direction, withAnchor ...bool) *int {
	includeAnchor := len(withAnchor) > 0 && withAnchor[0]
	if anchor == nil {
		return firstOrLastEnabled(candidates, direction)
	}
	start := *anchor
	if !includeAnchor {
		start += int(direction)
	}
	count := len(candidates)
	if direction == DirectionForward {
		from, to := PySliceBounds(count, start, count)
		index := start
		for position := from; position < to; position++ {
			if !CandidateDisabled(candidates[position]) {
				result := index
				return &result
			}
			index++
		}
		return nil
	}
	from, to := PySliceBounds(count, 0, start+1)
	index := start
	for position := to - 1; position >= from; position-- {
		if !CandidateDisabled(candidates[position]) {
			result := index
			return &result
		}
		index--
	}
	return nil
}

// PySliceBounds normalizes a Python slice [start:stop] (step 1) over a
// sequence of length n, returning the clamped [from, to) bounds.
func PySliceBounds(n, start, stop int) (int, int) {
	if start < 0 {
		start += n
		if start < 0 {
			start = 0
		}
	} else if start > n {
		start = n
	}
	if stop < 0 {
		stop += n
		if stop < 0 {
			stop = 0
		}
	} else if stop > n {
		stop = n
	}
	if stop < start {
		stop = start
	}
	return start, stop
}
