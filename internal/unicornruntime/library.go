package unicornruntime

// Library owns a loaded Unicorn library and its dependencies.
type Library struct {
	Handle uintptr
	Close  func() error
}
