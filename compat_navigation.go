package textual

// Compatibility facade for package navigation.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txnavigation "github.com/chhongzh/go-textualize/navigation"
)

// Direction determines navigation direction (Python's Direction type alias,
// Literal[-1, 1]).
//
// In a vertical setting, 1 points down and -1 points up. In a horizontal
// setting, 1 points right and -1 points left.
type Direction = txnavigation.Direction

// Navigation directions.
const DirectionBackward = txnavigation.DirectionBackward

// Named aliases for the two directions.
const DirectionDown = txnavigation.DirectionDown

// Navigation directions.
const DirectionForward = txnavigation.DirectionForward

// Named aliases for the two directions.
const DirectionLeft = txnavigation.DirectionLeft

// Named aliases for the two directions.
const DirectionRight = txnavigation.DirectionRight

// Named aliases for the two directions.
const DirectionUp = txnavigation.DirectionUp

// Disableable is implemented by non-widgets that have an enabled/disabled
// status (Python's Disableable protocol). Values passed to the navigation
// helpers need not implement it: a `Disabled` bool field or `IsDisabled()` /
// `Disabled()` method is also recognised.
type Disableable = txnavigation.Disableable

// FindFirstEnabled finds the first enabled candidate in a sequence of
// possibly-disabled objects (Python's find_first_enabled).
//
// It returns a pointer to the index of the first enabled candidate, or nil if
// none were available.
func FindFirstEnabled[T any](candidates []T) *int {
	return txnavigation.FindFirstEnabled[T](candidates)
}

// FindLastEnabled finds the last enabled candidate in a sequence of
// possibly-disabled objects (Python's find_last_enabled).
//
// It returns a pointer to the index of the last enabled candidate, or nil if
// none were available.
func FindLastEnabled[T any](candidates []T) *int {
	return txnavigation.FindLastEnabled[T](candidates)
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
	return txnavigation.FindNextEnabled[T](candidates, anchor, direction)
}

// FindNextEnabledNoWrap finds the next enabled object starting from the given
// anchor without wrapping (Python's find_next_enabled_no_wrap).
//
// withAnchor indicates whether to consider the anchor itself.
//
// It returns the index of the next enabled object, or nil if none are
// available.
func FindNextEnabledNoWrap[T any](candidates []T, anchor *int, direction Direction, withAnchor ...bool) *int {
	return txnavigation.FindNextEnabledNoWrap[T](candidates, anchor, direction, withAnchor...)
}

// GetDirectedDistance computes the distance going from start to index in the
// given direction (Python's get_directed_distance).
//
// Starting at start, this is the number of steps you need to take in the
// given direction to reach index, assuming there is wrapping at 0 and wrapAt.
// This is also the smallest non-negative integer solution d to
// (start + d * direction) % wrapAt == index.
var GetDirectedDistance = txnavigation.GetDirectedDistance
