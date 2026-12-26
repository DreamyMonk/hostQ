package system

// Min and Max work for the sizes that hostQ counts with.
func Min[T int | int64](a, b T) T {
	if a < b {
		return a
	}
	return b
}

func Max[T int | int64](a, b T) T {
	if a > b {
		return a
	}
	return b
}
