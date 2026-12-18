package iterator

import "github.com/ajromen/LSM-KV-Engine/pkg/apperr"

// Unsupported holds a deferred error reported by an iterator whose requested
// navigation operation is not implemented (for example reverse iteration).
// Embedding it in an iterator gives that iterator an Err() method without
// changing the forward-only Iterator interface.
type Unsupported struct {
	err error
}

// Fail records the first unsupported-operation error.
func (u *Unsupported) Fail(op string) {
	if u.err == nil {
		u.err = apperr.New(apperr.CodeUnimplemented, op, "operation is not implemented")
	}
}

// SetErr records the first error encountered by an iterator.
func (u *Unsupported) SetErr(err error) {
	if u.err == nil {
		u.err = err
	}
}

func (u *Unsupported) Err() error { return u.err }

// ErrorIterator is implemented by iterators that can report deferred errors.
type ErrorIterator interface {
	Err() error
}

// ErrOf returns the deferred error of it, including errors reported by an
// inner iterator, if any. It never panics and returns nil for unknown types.
func ErrOf[T any](it Iterator[T]) error {
	if it == nil {
		return nil
	}
	if ei, ok := it.(ErrorIterator); ok {
		return ei.Err()
	}
	return nil
}
