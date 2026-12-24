package unicornruntime

import (
	"errors"
	"testing"
)

func TestLifecycleCloseWaitsAndSharesResult(t *testing.T) {
	l := Lifecycle{Handle: 7}
	handle, done, err := l.Begin()
	if err != nil || handle != 7 {
		t.Fatalf("begin = %d, %v", handle, err)
	}
	failure := errors.New("cleanup failed")
	result := make(chan error, 2)
	started, release := make(chan uintptr, 1), make(chan struct{})
	go func() { result <- l.Close(func(h uintptr) error { started <- h; <-release; return failure }) }()
	select {
	case <-started:
		t.Fatal("cleanup ran before active operation finished")
	default:
	}
	done()
	if h := <-started; h != handle {
		t.Fatalf("cleanup handle = %d", h)
	}
	go func() { result <- l.Close(func(uintptr) error { t.Error("cleanup ran twice"); return nil }) }()
	if _, _, err := l.Begin(); !errors.Is(err, ErrEngineClosed) {
		t.Fatalf("operation during close = %v", err)
	}
	close(release)
	if first, second := <-result, <-result; first != failure || second != failure || l.Handle != 0 {
		t.Fatalf("close results = %v, %v; handle = %d", first, second, l.Handle)
	}
}
