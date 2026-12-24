package emulator

func messageHandlerGroup10(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "allKeys":
		return (*Runtime).messageGroup17
	case "doubleValue":
		return (*Runtime).messageGroup18
	case "floatValue":
		return (*Runtime).messageGroup18
	case "integerValue":
		return (*Runtime).messageGroup18
	case "intValue":
		return (*Runtime).messageGroup18
	case "longLongValue":
		return (*Runtime).messageGroup18
	case "unsignedIntegerValue":
		return (*Runtime).messageGroup18
	case "unsignedLongLongValue":
		return (*Runtime).messageGroup18
	case "boolValue":
		return (*Runtime).messageGroup18
	case "localizedDescription":
		return (*Runtime).messageGroup19
	case "localizedFailureReason":
		return (*Runtime).messageGroup19
	case "localizedRecoverySuggestion":
		return (*Runtime).messageGroup19
	default:
		return nil
	}
}
func messageHandlerGroup11(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "domain":
		return (*Runtime).messageGroup19
	case "userInfo":
		return (*Runtime).messageGroup19
	case "code":
		return (*Runtime).messageGroup19
	case "cStringUsingEncoding:":
		return (*Runtime).messageGroup19
	case "UTF8String":
		return (*Runtime).messageGroup19
	case "dataUsingEncoding:":
		return (*Runtime).messageGroup20
	case
		"base64EncodedStringWithOptions:":
		return (*Runtime).messageGroup20
	case "removeAllObjects":
		return (*Runtime).messageGroup20
	case "removeObjectForKey:":
		return (*Runtime).messageGroup20
	case "addEntriesFromDictionary:":
		return (*Runtime).messageGroup21
	case "initWithArray:":
		return (*Runtime).messageGroup21
	case "initWithDictionary:":
		return (*Runtime).messageGroup21
	default:
		return nil
	}
}
func messageHandlerGroup12(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "initWithDictionary:copyItems:":
		return (*Runtime).messageGroup21
	case "rangeOfString:options:":
		return (*Runtime).messageGroup22
	case "rangeOfString:":
		return (*Runtime).messageGroup22
	case "invertedSet":
		return (*Runtime).messageGroup22
	case "stringByTrimmingCharactersInSet:":
		return (*Runtime).messageGroup22
	case "rangeOfCharacterFromSet:":
		return (*Runtime).messageGroup23
	case "rangeOfCharacterFromSet:options:":
		return (*Runtime).messageGroup23
	case "substringFromIndex:":
		return (*Runtime).messageGroup24
	case "substringToIndex:":
		return (*Runtime).messageGroup24
	case "substringWithRange:":
		return (*Runtime).messageGroup24
	case "hasSuffix:":
		return (*Runtime).messageGroup24
	case "containsString:":
		return (*Runtime).messageGroup24
	default:
		return nil
	}
}
func messageHandlerGroup13(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "caseInsensitiveCompare:":
		return (*Runtime).messageGroup24
	case "hasPrefix:":
		return (*Runtime).messageGroup24
	default:
		return nil
	}
}

func (r *Runtime) message(receiver uint64, selector string, super bool) {
	class, meta, object, handled := r.resolveMessageReceiver(receiver, selector)
	if handled {
		return
	}
	if r.messagePreamble1(receiver, selector, class, meta, super, object) {
		return
	}
	if r.messagePreamble2(receiver, selector, class, meta, object) {
		return
	}
	if r.messagePreamble3(receiver, selector, class, meta, object) {
		return
	}
	if meta {
		r.classMessage(receiver, selector, class, object)
		return
	}

	if handler := messageHandler(selector); handler != nil {
		handler(r, receiver, selector, class, object)
		return
	}
	panic("unsupported instance message " + methodKey(class, selector, false))
}
func classMessageHandler(selector string) func(*Runtime, uint64, string, string, *Object) {
	if handler := classMessageHandlerGroup1(selector); handler != nil {
		return handler
	}
	if handler := classMessageHandlerGroup2(selector); handler != nil {
		return handler
	}
	if handler := classMessageHandlerGroup3(selector); handler != nil {
		return handler
	}
	if handler := classMessageHandlerGroup4(selector); handler != nil {
		return handler
	}
	if handler := classMessageHandlerGroup5(selector); handler != nil {
		return handler
	}
	if handler := classMessageHandlerGroup6(selector); handler != nil {
		return handler
	}
	return nil
}
func classMessageHandlerGroup1(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "instanceMethodForSelector:":
		return (*Runtime).classMessageGroup1
	case "alloc":
		return (*Runtime).classMessageGroup1
	case "allocWithZone:":
		return (*Runtime).classMessageGroup1
	case "new":
		return (*Runtime).classMessageGroup1
	case "isSubclassOfClass:":
		return (*Runtime).classMessageGroup1
	case "class":
		return (*Runtime).classMessageGroup1
	case "setWithObjects:":
		return (*Runtime).classMessageGroup1
	case "arrayWithObjects:":
		return (*Runtime).classMessageGroup1
	case "dictionaryWithDictionary:":
		return (*Runtime).classMessageGroup2
	case "fileURLWithPath:":
		return (*Runtime).classMessageGroup2
	case "fileURLWithPath:isDirectory:":
		return (*Runtime).classMessageGroup2
	case "URLWithString:":
		return (*Runtime).classMessageGroup2
	default:
		return nil
	}
}
func classMessageHandlerGroup2(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "setWithObject:":
		return (*Runtime).classMessageGroup2
	case "arrayWithObject:":
		return (*Runtime).classMessageGroup2
	case "setWithArray:":
		return (*Runtime).classMessageGroup2
	case "UUID":
		return (*Runtime).classMessageGroup2
	case "distantPast":
		return (*Runtime).classMessageGroup2
	case "distantFuture":
		return (*Runtime).classMessageGroup3
	case "dateWithTimeIntervalSinceNow:":
		return (*Runtime).classMessageGroup3
	case "dateWithTimeIntervalSince1970:":
		return (*Runtime).classMessageGroup3
	case "date":
		return (*Runtime).classMessageGroup3
	case "now":
		return (*Runtime).classMessageGroup3
	case "defaultSessionConfiguration":
		return (*Runtime).classMessageGroup3
	case "ephemeralSessionConfiguration":
		return (*Runtime).classMessageGroup3
	default:
		return nil
	}
}
func classMessageHandlerGroup3(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "interfaceWithProtocol:":
		return (*Runtime).classMessageGroup3
	case "currentThread":
		return (*Runtime).classMessageGroup3
	case "isMainThread":
		return (*Runtime).classMessageGroup3
	case "null":
		return (*Runtime).classMessageGroup4
	case "standardUserDefaults":
		return (*Runtime).classMessageGroup4
	case "preferredLanguages":
		return (*Runtime).classMessageGroup4
	case "decimalDigitCharacterSet":
		return (*Runtime).classMessageGroup4
	case "characterSetWithCharactersInString:":
		return (*Runtime).classMessageGroup4
	case "currentLocale":
		return (*Runtime).classMessageGroup4
	case "systemLocale":
		return (*Runtime).classMessageGroup4
	case "defaultManager":
		return (*Runtime).classMessageGroup4
	case "bundleWithPath:":
		return (*Runtime).classMessageGroup5
	default:
		return nil
	}
}
func classMessageHandlerGroup4(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "bundleForClass:":
		return (*Runtime).classMessageGroup5
	case "mainBundle":
		return (*Runtime).classMessageGroup5
	case "processInfo":
		return (*Runtime).classMessageGroup5
	case "dictionary":
		return (*Runtime).classMessageGroup5
	case "dictionaryWithCapacity:":
		return (*Runtime).classMessageGroup5
	case "weakToStrongObjectsMapTable":
		return (*Runtime).classMessageGroup5
	case "weakToWeakObjectsMapTable":
		return (*Runtime).classMessageGroup5
	case "strongToWeakObjectsMapTable":
		return (*Runtime).classMessageGroup5
	case "strongToStrongObjectsMapTable":
		return (*Runtime).classMessageGroup5
	case "set":
		return (*Runtime).classMessageGroup5
	case "setWithCapacity:":
		return (*Runtime).classMessageGroup5
	case "array":
		return (*Runtime).classMessageGroup5
	default:
		return nil
	}
}
func classMessageHandlerGroup5(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "arrayWithCapacity:":
		return (*Runtime).classMessageGroup5
	case "numberWithDouble:":
		return (*Runtime).classMessageGroup6
	case "numberWithFloat:":
		return (*Runtime).classMessageGroup6
	case "numberWithBool:":
		return (*Runtime).classMessageGroup6
	case "numberWithInteger:":
		return (*Runtime).classMessageGroup6
	case "numberWithInt:":
		return (*Runtime).classMessageGroup6
	case "numberWithUnsignedInteger:":
		return (*Runtime).classMessageGroup6
	case "numberWithLongLong:":
		return (*Runtime).classMessageGroup6
	case "numberWithUnsignedLongLong:":
		return (*Runtime).classMessageGroup6
	case "dictionaryWithObjects:forKeys:count:":
		return (*Runtime).classMessageGroup6
	case "setWithObjects:count:":
		return (*Runtime).classMessageGroup6
	case "arrayWithObjects:count:":
		return (*Runtime).classMessageGroup6
	default:
		return nil
	}
}
func classMessageHandlerGroup6(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "stringWithFormat:":
		return (*Runtime).classMessageGroup7
	case "stringWithUTF8String:":
		return (*Runtime).classMessageGroup7
	case "errorWithDomain:code:userInfo:":
		return (*Runtime).classMessageGroup7
	default:
		return nil
	}
}
func (r *Runtime) classMessage(receiver uint64, selector string, class string, object *Object) {
	handler := classMessageHandler(selector)
	if handler == nil {

		panic("unsupported class message " + methodKey(class, selector, true))
	}
	handler(r, receiver, selector, class, object)
}
