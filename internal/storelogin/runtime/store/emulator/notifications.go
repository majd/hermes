package emulator

func (r *Runtime) notificationMessage(receiver uint64, class, selector string, meta bool) bool {
	if meta && class == "NSNotificationCenter" && selector == "defaultCenter" {
		if r.notificationCenter == 0 {
			r.notificationCenter = r.New(class, nil)
		}
		r.set(r.notificationCenter)
		return true
	}
	if class == "NSNotification" {
		return r.notificationValue(receiver, selector)
	}
	if meta || class != "NSNotificationCenter" {
		return false
	}
	return r.notificationCenterMessage(selector)
}

func (r *Runtime) notificationValue(receiver uint64, selector string) bool {
	switch selector {
	case "name", "object", "userInfo":
		r.set(r.objects[receiver].Properties[selector])
		return true
	default:
		return false
	}
}

func (r *Runtime) notificationCenterMessage(selector string) bool {
	switch selector {
	case "addObserver:selector:name:object:":
		r.addNotificationObserver()
	case "postNotificationName:object:userInfo:", "postNotificationName:object:":
		r.postNotification(selector)
	case "removeObserver:", "removeObserver:name:object:":
		r.removeNotificationObserver()
	default:
		return false
	}
	r.set(0)
	return true
}

func (r *Runtime) addNotificationObserver() {
	observer := r.New("HostObserver", nil)
	object := r.objects[observer]
	object.Properties = map[string]uint64{"observer": r.arg(2), "selector": r.arg(3), "name": r.arg(4), "object": r.arg(5)}
	if r.observers == nil {
		r.observers = map[uint64]*Object{}
	}
	r.observers[observer] = object
}

func (r *Runtime) postNotification(selector string) {
	name, object := r.arg(2), r.arg(3)
	info := uint64(0)
	if selector == "postNotificationName:object:userInfo:" {
		info = r.arg(4)
	}
	notification := r.New("NSNotification", nil)
	r.objects[notification].Properties = map[string]uint64{"name": name, "object": object, "userInfo": info}
	for _, observer := range r.observers {
		if !r.matchesNotification(observer, name, object) {
			continue
		}
		target, callback := observer.Properties["observer"], r.cstring(observer.Properties["selector"])
		r.pending = append(r.pending, r.hostBlock(func() { r.delegateCall(target, callback, []uint64{notification}, func() { r.set(0) }) }))
	}
}

func (r *Runtime) matchesNotification(observer *Object, name, object uint64) bool {
	if value := observer.Properties["name"]; value != 0 && r.String(value) != r.String(name) {
		return false
	}
	return observer.Properties["object"] == 0 || observer.Properties["object"] == object
}

func (r *Runtime) removeNotificationObserver() {
	for key, observer := range r.observers {
		if key == r.arg(2) || observer.Properties["observer"] == r.arg(2) {
			delete(r.observers, key)
		}
	}
}
