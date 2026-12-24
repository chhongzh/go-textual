package pycompat

// This file is a faithful Go port of textual/_immutable_sequence_view.py.

import (
	"fmt"
	"iter"
)

// ImmutableSequenceView wraps a sequence of some sort, but does not allow
// modification.
//
// The wrapped sequence is a Go slice. Indexing and slicing follow Python
// sequence semantics (negative indexes are supported, slice bounds are
// clamped as in Python). Element types must be comparable so that Contains
// and Index use the same equality semantics as Python's == on the element
// objects.
type ImmutableSequenceView[T comparable] struct {
	wrap []T
}

// NewImmutableSequenceView initialises the immutable sequence view wrapping
// the given slice.
//
// As in Python the slice is wrapped, not copied.
func NewImmutableSequenceView[T comparable](wrap []T) ImmutableSequenceView[T] {
	return ImmutableSequenceView[T]{wrap: wrap}
}

// Len returns the number of elements in the view.
func (v ImmutableSequenceView[T]) Len() int { return len(v.wrap) }

// LenHint returns the length hint (Python's __length_hint__).
func (v ImmutableSequenceView[T]) LenHint() int { return len(v.wrap) }

// IsEmpty reports whether the view contains no elements (the negation of
// Python's bool(view)).
func (v ImmutableSequenceView[T]) IsEmpty() bool { return len(v.wrap) == 0 }

// At returns the item at index, supporting Python-style negative indices.
//
// It panics if index is out of range, mirroring Python's IndexError.
func (v ImmutableSequenceView[T]) At(index int) T {
	original := index
	if index < 0 {
		index += len(v.wrap)
	}
	if index < 0 || index >= len(v.wrap) {
		panic(fmt.Sprintf("ImmutableSequenceView index out of range: %d", original))
	}
	return v.wrap[index]
}

// normalizeSliceBound applies Python's slice bound normalization to an
// explicit start or stop value: negative values count from the end and the
// result is clamped to [0, length].
func NormalizeSliceBound(index int, length int) int {
	if index < 0 {
		index += length
		if index < 0 {
			return 0
		}
	}
	if index > length {
		return length
	}
	return index
}

// Slice returns a new ImmutableSequenceView containing the items from start
// (inclusive) to stop (exclusive), following Python slice semantics for
// negative and out-of-range bounds.
//
// To slice without a lower or upper bound pass 0 or Len() respectively (for
// example, view.Slice(0, view.Len()) is Python's view[:]).
func (v ImmutableSequenceView[T]) Slice(start int, stop int) ImmutableSequenceView[T] {
	length := len(v.wrap)
	start = NormalizeSliceBound(start, length)
	stop = NormalizeSliceBound(stop, length)
	if stop < start {
		stop = start
	}
	result := make([]T, stop-start)
	copy(result, v.wrap[start:stop])
	return ImmutableSequenceView[T]{wrap: result}
}

// SliceStep returns a new ImmutableSequenceView containing a slice with the
// given step, following Python's extended slice semantics for explicit start
// and stop values.
//
// Because Go has no way to distinguish an omitted bound from an explicit
// negative one, both bounds are always explicit here. For a full reverse
// slice use SliceStep(v.Len()-1, -v.Len()-1, -1) (equivalent to Python's
// view[::-1]).
func (v ImmutableSequenceView[T]) SliceStep(start int, stop int, step int) ImmutableSequenceView[T] {
	if step == 0 {
		panic("slice step cannot be zero")
	}
	length := len(v.wrap)
	result := make([]T, 0)
	if step > 0 {
		start = NormalizeSliceBound(start, length)
		stop = NormalizeSliceBound(stop, length)
		for index := start; index < stop; index += step {
			result = append(result, v.wrap[index])
		}
	} else {
		start = normalizeReverseBound(start, length)
		stop = normalizeReverseBound(stop, length)
		for index := start; index > stop; index += step {
			result = append(result, v.wrap[index])
		}
	}
	return ImmutableSequenceView[T]{wrap: result}
}

// normalizeReverseBound normalizes a slice bound for a negative slice step,
// matching Python's PySlice_AdjustIndices.
func normalizeReverseBound(bound, length int) int {
	if bound < 0 {
		bound += length
		if bound < -1 {
			bound = -1
		}
		return bound
	}
	if bound >= length {
		return length - 1
	}
	return bound
}

// All returns an iterator over the elements of the view (Python's __iter__).
func (v ImmutableSequenceView[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, item := range v.wrap {
			if !yield(item) {
				return
			}
		}
	}
}

// Reverse returns an iterator over the elements in reverse order (Python's
// __reversed__).
func (v ImmutableSequenceView[T]) Reverse() iter.Seq[T] {
	return func(yield func(T) bool) {
		for index := len(v.wrap) - 1; index >= 0; index-- {
			if !yield(v.wrap[index]) {
				return
			}
		}
	}
}

// Values returns a copy of the wrapped sequence in order.
func (v ImmutableSequenceView[T]) Values() []T {
	result := make([]T, len(v.wrap))
	copy(result, v.wrap)
	return result
}

// Contains reports whether item is in the view (Python's `item in view`).
func (v ImmutableSequenceView[T]) Contains(item T) bool {
	for _, candidate := range v.wrap {
		if candidate == item {
			return true
		}
	}
	return false
}

// Index returns the index of the first occurrence of item at or after
// optional start and before optional stop, or -1 if it is not present.
//
// The optional bounds mirror Python's Sequence.index(item, start=0,
// stop=maxsize): pass zero, one (start) or two (start, stop) values. Python
// raises ValueError when the item is not found; the Go-idiomatic -1 result is
// returned instead.
func (v ImmutableSequenceView[T]) Index(item T, bounds ...int) int {
	if len(bounds) > 2 {
		panic("Index accepts at most start and stop bounds")
	}
	length := len(v.wrap)
	start, stop := 0, length
	if len(bounds) > 0 {
		start = NormalizeSliceBound(bounds[0], length)
	}
	if len(bounds) > 1 {
		stop = NormalizeSliceBound(bounds[1], length)
	}
	for index := start; index < stop; index++ {
		if v.wrap[index] == item {
			return index
		}
	}
	return -1
}
