package emulator

func messageHandler(selector string) func(*Runtime, uint64, string, string, *Object) {
	if handler := messageHandlerGroup1(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup2(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup3(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup4(selector); handler !=
		nil {
		return handler
	}
	if handler := messageHandlerGroup5(selector); handler != nil {
		return handler
	}
	if handler :=
		messageHandlerGroup6(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup7(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup8(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup9(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup10(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup11(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup12(selector); handler != nil {
		return handler
	}
	if handler := messageHandlerGroup13(selector); handler != nil {
		return handler
	}
	return nil
}
func messageHandlerGroup1(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "initWithMachServiceName:options:":
		return (*Runtime).messageGroup1
	case "_setQueue:":
		return (*Runtime).messageGroup1
	case "setRemoteObjectInterface:":
		return (*Runtime).messageGroup1
	case "setInterruptionHandler:":
		return (*Runtime).messageGroup1
	case "setInvalidationHandler:":
		return (*Runtime).messageGroup1
	case "remoteObjectProxyWithErrorHandler:":
		return (*Runtime).messageGroup1
	case "resume":
		return (*Runtime).messageGroup1
	case "invalidate":
		return (*Runtime).messageGroup1
	case "setClass:forSelector:argumentIndex:ofReply:":
		return (*Runtime).messageGroup1
	case "setClasses:forSelector:argumentIndex:ofReply:":
		return (*Runtime).messageGroup1
	case "setInterface:forSelector:argumentIndex:ofReply:":
		return (*Runtime).messageGroup1
	case "addOperationWithBlock:":
		return (*Runtime).messageGroup1
	default:
		return nil
	}
}
func messageHandlerGroup2(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "lock":
		return (*Runtime).messageGroup1
	case "unlock":
		return (*Runtime).messageGroup1
	case "signal":
		return (*Runtime).messageGroup1
	case "broadcast":
		return (*Runtime).messageGroup1
	case "wait":
		return (*Runtime).messageGroup2
	case "waitUntilDate:":
		return (*Runtime).messageGroup2
	case "createDirectoryAtURL:withIntermediateDirectories:attributes:error:":
		return (*Runtime).messageGroup2
	case "createDirectoryAtPath:withIntermediateDirectories:attributes:error:":
		return (*Runtime).messageGroup2
	case "isWritableFileAtPath:":
		return (*Runtime).messageGroup2
	case "fileExistsAtPath:":
		return (*Runtime).messageGroup2
	case "fileExistsAtPath:isDirectory:":
		return (*Runtime).messageGroup2
	case "URLsForDirectory:inDomains:":
		return (*Runtime).messageGroup2
	default:
		return nil
	}
}
func messageHandlerGroup3(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "URLForDirectory:inDomain:appropriateForURL:create:error:":
		return (*Runtime).messageGroup2
	case "threadDictionary":
		return (*Runtime).messageGroup2
	case "boolForKey:":
		return (*Runtime).messageGroup3
	case "operatingSystemVersion":
		return (*Runtime).messageGroup3
	case "operatingSystemVersionString":
		return (*Runtime).messageGroup3
	case "initWithTimeIntervalSince1970:":
		return (*Runtime).messageGroup3
	case "initWithBytesNoCopy:length:encoding:freeWhenDone:":
		return (*Runtime).messageGroup3
	case "initWithBytesNoCopy:length:freeWhenDone:":
		return (*Runtime).messageGroup4
	case "timeIntervalSinceDate:":
		return (*Runtime).messageGroup4
	case "timeIntervalSinceNow":
		return (*Runtime).messageGroup4
	case "timeIntervalSince1970":
		return (*Runtime).messageGroup4
	case "timeIntervalSinceReferenceDate":
		return (*Runtime).messageGroup4
	default:
		return nil
	}
}
func messageHandlerGroup4(selector string) func(*Runtime,

	// No bundle resource files are mounted in this runtime. Foundation's
	// documented fallback is the supplied value, then the key itself.
	uint64, string, string, *Object) {
	switch selector {
	case "localizedStringForKey:value:table:":
		return (*Runtime).messageGroup4
	case "localeIdentifier":
		return (*Runtime).messageGroup5
	case "languageCode":
		return (*Runtime).messageGroup5
	case "infoDictionary":
		return (*Runtime).messageGroup5
	case "executableURL":
		return (*Runtime).messageGroup5
	case "bundleURL":
		return (*Runtime).messageGroup5
	case "bundleIdentifier":
		return (*Runtime).messageGroup5
	case "bundlePath":
		return (*Runtime).messageGroup5
	case "processName":
		return (*Runtime).messageGroup5
	case "environment":
		return (*Runtime).messageGroup5
	case "objectForInfoDictionaryKey:":
		return (*Runtime).messageGroup5
	case "initWithCapacity:":
		return (*Runtime).messageGroup5
	default:
		return nil
	}
}
func messageHandlerGroup5(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "appendFormat:":
		return (*Runtime).messageGroup5
	case "init":
		return (*Runtime).messageGroup6
	case "containsObject:":
		return (*Runtime).messageGroup6
	case "UUIDString":
		return (*Runtime).messageGroup6
	case "initWithFormat:":
		return (*Runtime).messageGroup6
	case "initWithFormat:locale:arguments:":
		return (*Runtime).messageGroup6
	case "initWithString:":
		return (*Runtime).messageGroup6
	case "stringByAppendingPathComponent:":
		return (*Runtime).messageGroup6
	case "stringByDeletingPathExtension":
		return (*Runtime).messageGroup6
	case "componentsJoinedByString:":
		return (*Runtime).messageGroup7
	case "componentsSeparatedByString:":
		return (*Runtime).messageGroup7
	case "sortedArrayUsingComparator:":
		return (*Runtime).messageGroup8
	default:
		return nil
	}
}
func messageHandlerGroup6(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "compare:":
		return (*Runtime).messageGroup9
	case "allObjects":
		return (*Runtime).messageGroup9
	case "firstObject":
		return (*Runtime).messageGroup9
	case "lastObject":
		return (*Runtime).messageGroup9
	case "objectAtIndex:":
		return (*Runtime).messageGroup9
	case "objectAtIndexedSubscript:":
		return (*Runtime).messageGroup9
	case "removeObjectsInArray:":
		return (*Runtime).messageGroup10
	case "removeObject:":
		return (*Runtime).messageGroup10
	case "addObjectsFromArray:":
		return (*Runtime).messageGroup10
	case "removeObjectAtIndex:":
		return (*Runtime).messageGroup11
	case "addObject:":
		return (*Runtime).messageGroup11
	case "path":
		return (*Runtime).messageGroup11
	default:
		return nil
	}
}
func messageHandlerGroup7(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "lastPathComponent":
		return (*Runtime).messageGroup11
	case "absoluteString":
		return (*Runtime).messageGroup11
	case "stringValue":
		return (*Runtime).messageGroup11
	case "description":
		return (*Runtime).messageGroup11
	case "lowercaseString":
		return (*Runtime).messageGroup12
	case "uppercaseString":
		return (*Runtime).messageGroup12
	case "appendString:":
		return (*Runtime).messageGroup12
	case "stringByAppendingString:":
		return (*Runtime).messageGroup12
	case "initWithDomain:code:userInfo:":
		return (*Runtime).messageGroup12
	case "copy":
		return (*Runtime).messageGroup12
	case "retain":
		return (*Runtime).messageGroup12
	case "autorelease":
		return (*Runtime).messageGroup12
	default:
		return nil
	}
}
func messageHandlerGroup8(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "copyWithZone:":
		return (*Runtime).messageGroup12
	case "mutableCopy":
		return (*Runtime).messageGroup12
	case "mutableCopyWithZone:":
		return (*Runtime).messageGroup12
	case "release":
		return (*Runtime).messageGroup13
	case "class":
		return (*Runtime).messageGroup13
	case "isKindOfClass:":
		return (*Runtime).messageGroup13
	case "isEqualToDate:":
		return (*Runtime).messageGroup13
	case "isEqual:":
		return (*Runtime).messageGroup13
	case "isEqualToString:":
		return (*Runtime).messageGroup13
	case "isEqualToDictionary:":
		return (*Runtime).messageGroup13
	case "isEqualToArray:":
		return (*Runtime).messageGroup13
	case "length":
		return (*Runtime).messageGroup13
	default:
		return nil
	}
}
func messageHandlerGroup9(selector string) func(*Runtime, uint64, string, string, *Object) {
	switch selector {
	case "count":
		return (*Runtime).messageGroup13
	case "valueForKey:":
		return (*Runtime).messageGroup13
	case "__swift_objectForKeyedSubscript:":
		return (*Runtime).messageGroup13
	case "objectForKey:":
		return (*Runtime).messageGroup13
	case "objectForKeyedSubscript:":
		return (*Runtime).messageGroup13
	case "setObject:forKey:cost:":
		return (*Runtime).messageGroup14
	case "setValue:forKey:":
		return (*Runtime).messageGroup14
	case "setObject:forKey:":
		return (*Runtime).messageGroup14
	case "setObject:forKeyedSubscript:":
		return (*Runtime).messageGroup14
	case "countByEnumeratingWithState:objects:count:":
		return (*Runtime).messageGroup15
	case "enumerateKeysAndObjectsUsingBlock:":
		return (*Runtime).messageGroup16
	case "allValues":
		return (*Runtime).messageGroup17
	default:
		return nil
	}
}
