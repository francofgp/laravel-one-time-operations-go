package onetime

import (
	"context"
	"fmt"
)

// ProcessOperation is the queued job that processes an operation. It carries
// only the operation's name and finds the operation in the application's list
// when it runs, as the PHP package's OneTimeOperationProcessJob does.
type ProcessOperation struct {
	Name string `json:"name"`
}

// Handle runs the operation's Process function.
func (j ProcessOperation) Handle(ctx context.Context) error {
	operation, ok := From(ctx).Find(j.Name)
	if !ok {
		return fmt.Errorf("onetime: there's no operation named %s", j.Name)
	}

	return operation.Process(ctx)
}
