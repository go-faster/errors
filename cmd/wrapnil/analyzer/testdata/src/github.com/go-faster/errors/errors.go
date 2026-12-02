// Package errors is a stub of github.com/go-faster/errors for tests.
package errors

import "errors"

func New(text string) error                          { return errors.New(text) }
func Errorf(format string, a ...any) error           { return errors.New(format) }
func Wrap(err error, message string) error           { return errors.New(message) }
func Wrapf(err error, format string, a ...any) error { return errors.New(format) }
func Is(err, target error) bool                      { return errors.Is(err, target) }
func As(err error, target any) bool                  { return errors.As(err, target) }

func Join(errs ...error) error { return errors.Join(errs...) }
