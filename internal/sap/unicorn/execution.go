package unicorn

import (
	"errors"
	"fmt"
	"runtime"
	"time"
)

func (e *Engine) Start(begin, end uint64) error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	if err := e.executionError(nil); err != nil {
		return err
	}
	return e.executionError(e.err(e.api.emuStart(handle, begin, end, 0, 0)))
}

func (e *Engine) StartBounded(begin, end uint64, timeout time.Duration, instructionLimit uint64) error {
	if timeout <= 0 {
		return errors.New("unicorn timeout must be positive")
	}
	microseconds := uint64(timeout / time.Microsecond)
	if microseconds == 0 {
		microseconds = 1
	}
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	if err := e.executionError(nil); err != nil {
		return err
	}
	if err := e.executionError(e.err(e.api.emuStart(handle, begin, end, microseconds, instructionLimit))); err != nil {
		return err
	}
	var timedOut uint64
	if err := e.err(e.api.query(handle, queryTimeout, &timedOut)); err != nil {
		return fmt.Errorf("query Unicorn timeout: %w", err)
	}
	if timedOut != 0 {
		return fmt.Errorf("%w after %s", errTimeout, timeout)
	}
	return nil
}

// StartCounted executes until end or the instruction limit without starting
// Unicorn's wall-clock timer. It is useful for an outer guest that can spend a
// long time paused in host callbacks whose work is independently bounded.
func (e *Engine) StartCounted(begin, end, instructionLimit uint64) error {
	if instructionLimit == 0 {
		return errors.New("unicorn instruction limit must be positive")
	}
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	if err := e.executionError(nil); err != nil {
		return err
	}
	return e.executionError(e.err(e.api.emuStart(handle, begin, end, 0, instructionLimit)))
}

func (e *Engine) Stop() error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	return e.err(e.api.emuStop(handle))
}

func (e *Engine) Close() error {
	if e == nil {
		return nil
	}
	return e.lifecycle.Close(func(handle uintptr) error {
		runtime.SetFinalizer(e, nil)
		e.clearCodeHooks()
		loadedLibrary := e.library
		e.library = library{}
		var closeErr, libraryErr error
		if handle != 0 {
			closeErr = e.err(e.api.close(handle))
		}
		if loadedLibrary.Handle != 0 {
			libraryErr = loadedLibrary.Close()
		}
		return errors.Join(closeErr, libraryErr)
	})
}

func (e *Engine) beginOperation() (uintptr, func(), error) {
	if e == nil {
		return 0, nil, errEngineClosed
	}
	return e.lifecycle.Begin()
}

func (e *Engine) err(code int32) error {
	if code == 0 {
		return nil
	}
	message := "unknown error"
	if description := e.api.strerror(code); description != "" {
		message = description
	}
	return fmt.Errorf("unicorn error %d: %s", code, message)
}
