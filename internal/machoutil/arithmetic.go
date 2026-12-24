package machoutil

import (
	"errors"
	"math"
)

func AddSigned(value uint64, delta int64) (uint64, error) {
	if delta >= 0 {
		result, overflow := Add(value, uint64(delta))
		if overflow {
			return 0, errors.New("address overflow")
		}
		return result, nil
	}
	magnitude := uint64(-(delta + 1)) + 1
	if magnitude > value {
		return 0, errors.New("address underflow")
	}
	return value - magnitude, nil
}

func Add(left, right uint64) (uint64, bool) {
	return left + right, right > math.MaxUint64-left
}

func Align(value, alignment uint64) uint64 {
	return (value + alignment - 1) &^ (alignment - 1)
}
