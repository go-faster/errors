package a

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/go-faster/errors"
)

func value() (int, error) { return 0, nil }

func checked() error {
	v, err := value()
	if err != nil {
		return errors.Wrap(err, "value")
	}
	if v == 0 {
		return errors.Wrap(err, "zero") // want `the error passed to Wrap is always nil here`
	}
	return nil
}

func literal() error {
	return errors.Wrap(nil, "made") // want `the error passed to Wrap is always nil here`
}

func closeUnchecked(c io.Closer) error {
	return errors.Wrap(c.Close(), "close") // want `the error from .*Close.* is wrapped unchecked`
}

func tupleUnchecked() (int, error) {
	v, err := value()
	return v, errors.Wrapf(err, "value %d", 1) // want `the error from .*value.* is wrapped unchecked`
}

func param(err error) error {
	// Unknown: the caller may have checked it.
	return errors.Wrap(err, "param")
}

func nonNilSources() error {
	if _, err := os.Open("x"); err != nil {
		return errors.Wrap(err, "open")
	}
	_ = errors.Wrap(errors.New("a"), "b")
	_ = errors.Wrap(fmt.Errorf("a"), "b")
	_ = errors.Wrap(stderrors.New("a"), "b")
	return errors.Wrap(errors.Wrap(io.EOF, "a"), "b")
}

func is() error {
	_, err := os.Open("x")
	if errors.Is(err, os.ErrNotExist) {
		return errors.Wrap(err, "missing")
	}
	if stderrors.Is(err, os.ErrPermission) {
		return errors.Wrap(err, "denied")
	}
	var pe *os.PathError
	if !errors.As(err, &pe) {
		return nil
	}
	return errors.Wrap(err, "path")
}

func closure() error {
	var err error
	run := func() { _, err = value() }
	run()
	if err != nil {
		return errors.Wrap(err, "captured")
	}
	return nil
}

func deferred() (err error) {
	defer func() {
		if err != nil {
			err = errors.Wrap(err, "named result")
		}
	}()
	_, err = value()
	return err
}

type syntaxError struct{}

func (syntaxError) Error() string { return "syntax" }

func unexpected(eof bool) error {
	if eof {
		return &syntaxError{}
	}
	return errors.Wrap(&syntaxError{}, "token")
}

func maybe(ok bool) error {
	if ok {
		return nil
	}
	return &syntaxError{}
}

func helpers() error {
	if err := maybe(true); err != nil {
		return err
	}
	_ = errors.Wrap(unexpected(true), "expected")
	return errors.Wrap(maybe(false), "maybe") // want `the error from maybe is wrapped unchecked`
}

func done(ctx context.Context, srv *http.Server) error {
	select {
	case <-ctx.Done():
		return errors.Wrap(ctx.Err(), "done")
	default:
	}
	if ctx.Done() == nil {
		return errors.Wrap(context.Cause(ctx), "cause")
	}
	return errors.Wrap(srv.ListenAndServe(), "serve")
}

func join(errs []error) error {
	return errors.Wrap(errors.Join(errs...), "all")
}

func asFlood(err error) bool { return err != nil }

func ignored() error {
	_, err := value()
	if !asFlood(err) {
		return nil
	}
	return errors.Wrap(err, "flood") //wrapnil:ignore asFlood is true only for an error
}
