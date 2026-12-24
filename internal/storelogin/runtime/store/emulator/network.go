package emulator

import (
	"fmt"
	"math"
	"time"
)

func (r *Runtime) hostBlock(fn func()) uint64 {
	function := r.alloc(16)
	if err := r.MemWrite(function, []byte{0xc0, 0x03, 0x5f, 0xd6}); err != nil {
		panic(err)
	}
	r.callbacks[function] = fn
	descriptor := r.alloc(16)
	r.write64(descriptor+8, 32)
	block := r.alloc(32)
	r.write64(block+8, 1<<28)
	r.write64(block+16, function)
	r.write64(block+24, descriptor)
	return block
}
func (r *Runtime) importValue(value any) uint64 {
	if result, ok := r.importCollection(value); ok {
		return result
	}
	switch v := value.(type) {
	case nil:
		return 0
	case string:
		return r.New("NSString", v)
	case []byte:
		return r.New("NSData", v)
	case time.Time:
		return r.New("NSDate", v)
	case bool:
		return r.New("NSNumber", v)
	case int:
		return r.New("NSNumber", int64(v))
	case int64:
		return r.New("NSNumber", v)
	case uint64:
		return r.New("NSNumber", int64(v))
	case float64:
		if math.Trunc(v) == v && v >= math.MinInt64 && v < math.MaxInt64 {
			return r.New("NSNumber", int64(v))
		}
		return r.New("NSNumber", v)
	default:
		panic(fmt.Sprintf("unsupported Foundation import %T", v))
	}
}

func (r *Runtime) importCollection(value any) (uint64, bool) {
	switch values := value.(type) {
	case []any:
		result := make([]uint64, len(values))
		for index, item := range values {
			result[index] = r.importValue(item)
		}
		return r.New("NSArray", result), true
	case map[string]any:
		result := map[string]uint64{}
		for key, item := range values {
			result[key] = r.importValue(item)
		}
		return r.New("NSDictionary", result), true
	default:
		return 0, false
	}
}
