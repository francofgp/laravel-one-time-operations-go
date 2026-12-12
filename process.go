package onetime

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/console"
	"go.laravel.com/queue"
)

// isolationLock is the cache lock that operations:process --isolated holds,
// named as Laravel PHP names a command's isolation lock.
const isolationLock = "framework/command-operations:process"

// isolation is the --isolated flag. Like Laravel PHP's, it may be given alone,
// or with the status to exit with when another instance holds the lock, as in
// --isolated=12.
type isolation struct {
	on     bool
	status int
}

func (i *isolation) String() string {
	if !i.on {
		return "false"
	}

	return strconv.Itoa(i.status)
}

func (i *isolation) Set(value string) error {
	switch on, err := strconv.ParseBool(value); {
	case err == nil:
		*i = isolation{on: on}
	default:
		status, err := strconv.Atoi(value)
		if err != nil || status < 0 {
			return fmt.Errorf("--isolated takes no value or the status to exit with, not %q", value)
		}
		*i = isolation{on: true, status: status}
	}

	return nil
}

func (*isolation) IsBoolFlag() bool { return true }

// processCommand is operations:process, a port of the PHP package's
// OneTimeOperationsProcessCommand.
type processCommand struct {
	p *Package

	test, async, sync bool
	isolated          isolation
	queue             string
	tags              []string
}

func (*processCommand) Name() string { return "operations:process" }
func (*processCommand) Description() string {
	return "Process all unprocessed one-time operations"
}

func (cmd *processCommand) Flags(flags *flag.FlagSet) {
	cmd.tags = nil
	flags.BoolVar(&cmd.test, "test", false, "Process operation without tagging it as processed, so you can call it again")
	flags.BoolVar(&cmd.async, "async", false, "Ignore setting in operation and process all operations asynchronously")
	flags.BoolVar(&cmd.sync, "sync", false, "Ignore setting in operation and process all operations synchronously")
	flags.StringVar(&cmd.queue, "queue", "", "Set the `queue`, that all jobs will be dispatched to")
	flags.Func("tag", "Process only operations, that have one of the given `tag`s (repeatable)", func(tag string) error {
		cmd.tags = append(cmd.tags, tag)
		return nil
	})
	flags.Var(&cmd.isolated, "isolated", "Do not run the command if another instance of the command is already running; =`status` exits with that status")
}

func (*processCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "Name of specific operation; omit it to process every pending operation"}}
}

func (cmd *processCommand) Run(ctx context.Context, c *console.Console) error {
	if !cmd.isolated.on {
		return exit(c, cmd.run(ctx, c))
	}

	ran, err := cache.Lock(isolationLock, time.Hour).Run(ctx, func(ctx context.Context) error {
		return cmd.run(ctx, c)
	})
	if err != nil {
		return exit(c, err)
	}
	if !ran {
		c.Warnf("The [%s] command is already running.", cmd.Name())
		if cmd.isolated.status != 0 {
			return console.Exit(cmd.isolated.status)
		}
	}

	return nil
}

func (cmd *processCommand) run(ctx context.Context, c *console.Console) error {
	if cmd.test {
		c.Warn("Testmode! Operation won't be tagged as `processed`.")
	}
	if slices.Contains(cmd.tags, "") {
		return failure("Abort! Do not provide empty tags!")
	}
	if cmd.async && cmd.sync {
		return failure("Abort! Process either with --sync or --async.")
	}
	if len(c.Args) > 0 {
		return cmd.processOne(ctx, c, c.Args[0])
	}

	return cmd.processPending(ctx, c)
}

func (cmd *processCommand) processOne(ctx context.Context, c *console.Console, name string) error {
	name = strings.TrimSuffix(strings.TrimSuffix(name, ".php"), ".go")
	operation, ok := cmd.p.Find(name)
	if !ok {
		return failf("Operation %s does not exist.", name)
	}
	_, processed, err := cmd.p.processed(ctx, name)
	if err != nil {
		return err
	}
	if processed {
		again, err := c.Confirm(ctx, "Operation was processed before. Process it again?", false)
		if err != nil {
			return err
		}
		if !again {
			c.Info("Operation aborted.")
			return nil
		}
		c.Infof("Processing operation %s.", name)
	}
	if err := cmd.process(ctx, c, operation); err != nil {
		return err
	}
	c.NewLine()
	c.Info("Processing finished.")

	return nil
}

func (cmd *processCommand) processPending(ctx context.Context, c *console.Console) error {
	pending, err := cmd.p.pending(ctx)
	if err != nil {
		return err
	}
	message := "Processing operations."
	if len(cmd.tags) > 0 {
		message = fmt.Sprintf("Processing operations with tags (%s).", strings.Join(cmd.tags, ","))
		pending = slices.DeleteFunc(pending, func(operation Operation) bool {
			return !slices.Contains(cmd.tags, operation.Tag)
		})
	}
	if len(pending) == 0 {
		c.Info("No operations to process.")
		return nil
	}

	c.Info(message)
	for _, operation := range pending {
		if err := cmd.process(ctx, c, operation); err != nil {
			return err
		}
	}
	c.NewLine()
	c.Info("Processing finished.")

	return nil
}

// process dispatches the operation's job and, unless --test is on, records it
// as processed. Like the PHP package, an asynchronous operation counts as
// processed once it is dispatched.
func (cmd *processCommand) process(ctx context.Context, c *console.Console, operation Operation) error {
	async := cmd.isAsync(operation)
	job := ProcessOperation{Name: operation.Name}
	var err error
	if async {
		if name := cmd.queueFor(operation); name != "" {
			_, err = queue.OnQueue(name).Dispatch(ctx, job)
		} else {
			_, err = queue.Dispatch(ctx, job)
		}
	} else {
		err = queue.DispatchSync(ctx, job)
	}
	if err != nil {
		c.Linef("%s %s", operation.Name, c.Paint(console.Error, "FAIL"))
		return err
	}
	if !cmd.test {
		if err := cmd.p.store(ctx, operation.Name, async); err != nil {
			return err
		}
	}
	c.Linef("%s %s", operation.Name, c.Paint(console.Success, "DONE"))

	return nil
}

func (cmd *processCommand) isAsync(operation Operation) bool {
	switch {
	case cmd.async:
		return true
	case cmd.sync:
		return false
	default:
		return !operation.Sync
	}
}

func (cmd *processCommand) queueFor(operation Operation) string {
	if cmd.queue != "" {
		return cmd.queue
	}

	return operation.Queue
}
