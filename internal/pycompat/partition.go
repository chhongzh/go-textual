package pycompat

// partition.go is a faithful Go port of textual/_partition.py.

// Partition partitions values into two slices from a given predicate
// (Python's partition).
//
// The first returned slice contains the values where the predicate is false,
// and the second contains the values where the predicate is true. The relative
// order of values is preserved in each slice.
func Partition[T any](predicate func(T) bool, values []T) ([]T, []T) {
	falseValues := make([]T, 0)
	trueValues := make([]T, 0)
	for _, value := range values {
		if predicate(value) {
			trueValues = append(trueValues, value)
		} else {
			falseValues = append(falseValues, value)
		}
	}
	return falseValues, trueValues
}
