package emulator

func boolValue(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}
func (r *Runtime) kindOf(class, target string) bool {
	if class == target {
		return true
	}
	if target == "NSObject" {
		return true
	}
	for class != "" {
		c := r.classes[class]
		if c == nil {
			return false
		}
		if c.Super == target {
			return true
		}
		class = c.Super
	}
	return false
}
