package storelogin

type Error struct {
	Metadata        any
	underlyingError error
}

func (t Error) Error() string {
	return t.underlyingError.Error()
}

func (t Error) Unwrap() error {
	return t.underlyingError
}

func NewErrorWithMetadata(err error, metadata any) *Error {
	return &Error{
		underlyingError: err,
		Metadata:        metadata,
	}
}
