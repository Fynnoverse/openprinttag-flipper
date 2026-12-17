// Package nfcv is the tag layer for NFC-V (ISO 15693) readers other than a
// Flipper running the OpenPrintTag app: it reads and writes the whole memory
// of an OpenPrintTag over any Transceiver, with the rules of the Flipper app
// (changed blocks only, lock check, SLIX2 counter block, read-back
// verification). The behaviour is specified in docs/multi-reader/TAG-LAYER.md
// and pinned by the shared test vectors in docs/multi-reader/test-vectors.
package nfcv

import (
	"errors"
	"fmt"
)

var (
	// ErrNoResponse: the tag (or the field) did not answer in time.
	ErrNoResponse = errors.New("no response from the tag")
	// ErrLink: the answer was damaged (CRC error, collision, RF problem).
	ErrLink = errors.New("link error")
	// ErrNoTag: no tag came into the field in time.
	ErrNoTag = errors.New("No tag found in time.")
)

// IsTransport reports whether err is a transport error that may be retried
// (no response or link error), as opposed to a tag error or a refusal.
func IsTransport(err error) bool {
	return errors.Is(err, ErrNoResponse) || errors.Is(err, ErrLink)
}

// TagError is an answer frame with the error flag set; the tag said no.
// It is never retried.
type TagError struct{ Code byte }

func (e *TagError) Error() string { return fmt.Sprintf("tag error 0x%02X", e.Code) }

// Error is an error with a message for the person using the page, and the
// error behind it.
type Error struct {
	Msg string
	Err error
}

func (e *Error) Error() string { return e.Msg }
func (e *Error) Unwrap() error { return e.Err }

func errorf(cause error, format string, args ...any) *Error {
	return &Error{Msg: fmt.Sprintf(format, args...), Err: cause}
}
