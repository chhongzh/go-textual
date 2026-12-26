package pycompat

// loop.go is a Go port of textual/_loop.py.
//
// Python's loop helpers return iterables of tuples with first/last flags and
// index/value pairs. Go 1.23+ iterators (iter.Seq2) are the idiomatic
// equivalent of a lazy iterable; use slices.Collect or a range-over-func loop
// to consume them.

import "iter"

// LoopFirst iterates values, yielding (true, value) for the first value and
// (false, value) for the rest (Python's loop_first). An empty sequence yields
// nothing.
func LoopFirst[T any](values []T) iter.Seq2[bool, T] {
	return func(yield func(bool, T) bool) {
		for index, value := range values {
			if !yield(index == 0, value) {
				return
			}
		}
	}
}

// LoopLast iterates values, yielding (false, value) for all but the last value
// and (true, value) for the last value (Python's loop_last). An empty sequence
// yields nothing.
func LoopLast[T any](values []T) iter.Seq2[bool, T] {
	return func(yield func(bool, T) bool) {
		count := len(values)
		for index, value := range values {
			if !yield(index == count-1, value) {
				return
			}
		}
	}
}

// LoopItem is the value yielded by LoopFirstLast: the value together with
// first and last flags.
type LoopItem[T any] struct {
	First bool
	Last  bool
	Value T
}

// LoopFirstLast iterates values, yielding first and last flags alongside each
// value (Python's loop_first_last). An empty sequence yields nothing.
func LoopFirstLast[T any](values []T) iter.Seq[LoopItem[T]] {
	return func(yield func(LoopItem[T]) bool) {
		count := len(values)
		for index, value := range values {
			item := LoopItem[T]{
				First: index == 0,
				Last:  index == count-1,
				Value: value,
			}
			if !yield(item) {
				return
			}
		}
	}
}

// LoopFromIndex iterates over values in a sequence from a given starting
// index, optionally wrapping the index if it would go out of bounds
// (Python's loop_from_index).
//
// The first value yielded is a step from index, and index is yielded last.
// direction must be -1 or +1; any other value panics, mirroring the Python
// assertion.
func LoopFromIndex[T any](values []T, index int, direction int, wrap bool) iter.Seq2[int, T] {
	if direction != -1 && direction != 1 {
		panic("direction must be -1 or +1")
	}
	return func(yield func(int, T) bool) {
		count := len(values)
		if wrap {
			for step := 0; step < count; step++ {
				index = LoopPyMod(index+direction, count)
				if !yield(index, values[index]) {
					return
				}
			}
			return
		}
		if direction == 1 {
			for step := 0; step < count; step++ {
				index++
				if index >= count {
					return
				}
				if !yield(index, values[index]) {
					return
				}
			}
		} else {
			for step := 0; step < count; step++ {
				index--
				if index < 0 {
					return
				}
				if !yield(index, values[index]) {
					return
				}
			}
		}
	}
}

// LoopPyMod computes Python's non-negative modulo a % b for b > 0.
func LoopPyMod(a, b int) int {
	result := a % b
	if result < 0 {
		result += b
	}
	return result
}
