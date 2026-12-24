package unicornruntime

import (
	"errors"
	"sync"
)

var ErrEngineClosed = errors.New("unicorn engine is closed")

// Lifecycle serializes engine shutdown against operations. Handle must be
// initialized before use; callers must use Begin to access it thereafter.
type Lifecycle struct {
	Handle uintptr
	mu     sync.Mutex
	active sync.WaitGroup
	done   chan struct{}
	err    error
}

// Begin reserves the handle until the returned completion function is called.
func (l *Lifecycle) Begin() (uintptr, func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done != nil || l.Handle == 0 {
		return 0, nil, ErrEngineClosed
	}
	l.active.Add(1)
	return l.Handle, l.active.Done, nil
}

// Close runs cleanup once after active operations finish. Concurrent and later
// callers receive the same result, after cleanup has completed.
func (l *Lifecycle) Close(cleanup func(uintptr) error) error {
	l.mu.Lock()
	if l.done != nil {
		done := l.done
		l.mu.Unlock()
		<-done
		return l.err
	}
	l.done = make(chan struct{})
	l.mu.Unlock()
	l.active.Wait()
	handle := l.Handle
	l.Handle = 0
	l.err = cleanup(handle)
	close(l.done)
	return l.err
}
