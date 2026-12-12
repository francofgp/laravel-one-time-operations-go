package onetime

import (
	"errors"
	"fmt"

	"go.laravel.com/console"
)

// failure is a mistake in a command's input or in the application's files,
// such as an unknown operation or a filter that doesn't exist. Commands print
// it and exit with status 1, as the PHP package's commands do, without
// reporting it as an error of the application.
type failure string

func (f failure) Error() string { return string(f) }

// failf returns a [failure] with a formatted message.
func failf(format string, args ...any) error {
	return failure(fmt.Sprintf(format, args...))
}

// exit returns what a command's Run returns for err: for a failure, it prints
// the message and returns console.Exit(1); other errors, which Laravel prints
// and reports, are returned as they are.
func exit(c *console.Console, err error) error {
	if f, ok := errors.AsType[failure](err); ok {
		c.Error(f.Error())
		return console.Exit(1)
	}

	return err
}
