package emulator

import (
	"errors"
	"fmt"
)

func (r *Runtime) export(address uint64, active map[uint64]bool, depth int) (any, error) {
	if address == 0 {
		return nil, nil
	}
	if depth > 32 || active[address] {
		return nil, errors.New("cyclic or excessively nested guest value")
	}
	obj := r.objects[address]
	if obj == nil {
		return nil, fmt.Errorf("unknown exported object %#x", address)
	}
	active[address] = true
	defer delete(active, address)
	switch v := obj.Value.(type) {
	case map[string]uint64:
		result := map[string]any{}
		for k, p := range v {
			item, e := r.export(p, active, depth+1)
			if e != nil {
				return nil, e
			}
			result[k] = item
		}
		return result, nil
	case []uint64:
		result := make([]any, len(v))
		for i, p := range v {
			item, e := r.export(p, active, depth+1)
			if e != nil {
				return nil, e
			}
			result[i] = item
		}
		return result, nil
	default:
		return v, nil
	}
}

func (r *Runtime) queuePending(block, queue uint64) {
	if r.pendingQueues == nil {
		r.pendingQueues = map[uint64]uint64{}
	}
	r.pendingQueues[block] = queue
	r.pending = append(r.pending, block)
}
func (r *Runtime) nextPending() uint64 {
	for i, block := range r.pending {
		if q := r.objects[r.pendingQueues[block]]; q != nil && q.Properties["suspendCount"] != 0 {
			continue
		}
		r.pending = append(r.pending[:i], r.pending[i+1:]...)
		r.selectedQueue = r.pendingQueues[block]
		delete(r.pendingQueues, block)
		return block
	}
	return 0
}

func (r *Runtime) pendingCallback(block uint64, after func()) {
	previous := r.currentQueue
	r.currentQueue = r.selectedQueue
	r.callback(block, nil, func() { r.currentQueue = previous; after() })
}

func (r *Runtime) queueIsWithin(queue, target uint64) bool {
	for range 32 {
		if queue == target {
			return true
		}
		object := r.objects[queue]
		if object == nil {
			return false
		}
		queue = object.Properties["targetQueue"]
		if queue == 0 {
			return false
		}
	}
	panic("cyclic dispatch queue targets")
}

func recoveredError(stage string, value any) error {
	if cause, ok := value.(error); ok {
		return fmt.Errorf("%s: %w", stage, cause)
	}
	return fmt.Errorf("%s: %v", stage, value)
}
