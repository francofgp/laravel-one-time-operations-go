package onetime

import (
	"context"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// The statuses that operations:show lists and filters by.
const (
	statusPending   = "pending"
	statusProcessed = "processed"
	statusDisposed  = "disposed"
)

// showCommand is operations:show, a port of the PHP package's
// OneTimeOperationShowCommand.
type showCommand struct{ p *Package }

func (*showCommand) Name() string        { return "operations:show" }
func (*showCommand) Description() string { return "List of all one-time operations" }

func (*showCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "FILTER", Description: "List of filters: pending|processed|disposed; omit it to list every operation", Many: true}}
}

// showLine is an operation as operations:show lists it.
type showLine struct {
	Name        string
	Status      string
	ProcessedAt string
	Tag         string
}

func (cmd *showCommand) Run(ctx context.Context, c *console.Console) error {
	return exit(c, cmd.show(ctx, c))
}

func (cmd *showCommand) show(ctx context.Context, c *console.Console) error {
	valid := []string{statusPending, statusProcessed, statusDisposed}
	filters := make([]string, 0, len(c.Args))
	for _, filter := range c.Args {
		filter = strings.ToLower(filter)
		if !slices.Contains(valid, filter) {
			return failf("Given filter is not valid. Allowed filters: %s.", strings.Join(valid, "|"))
		}
		filters = append(filters, filter)
	}

	lines, err := cmd.p.listLines(ctx)
	if err != nil {
		return err
	}
	if len(filters) > 0 {
		lines = slices.DeleteFunc(lines, func(line showLine) bool { return !slices.Contains(filters, line.Status) })
	}
	if len(lines) == 0 {
		c.Info("No operations found.")
		return nil
	}

	rows := make([][]string, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, []string{line.Name, line.Tag, line.ProcessedAt, strings.ToUpper(line.Status)})
	}
	c.Table([]string{"Operation", "Tag", "Processed at", "Status"}, rows)

	return nil
}

// listLines returns every operation with its status: first the disposed ones
// (rows whose operation is no longer in the list), then the list's operations
// in name order, as the PHP package's operations:show does. A processed
// operation shows when it was first processed, as in PHP.
func (p *Package) listLines(ctx context.Context) ([]showLine, error) {
	records, err := p.allRecords(ctx)
	if err != nil {
		return nil, err
	}
	first := make(map[string]row, len(records))
	var lines []showLine
	for _, record := range records {
		if _, ok := first[record.Name]; !ok {
			first[record.Name] = record
		}
		if _, ok := p.byName[record.Name]; !ok {
			lines = append(lines, showLine{Name: record.Name, Status: statusDisposed, ProcessedAt: formatTime(record)})
		}
	}
	for _, operation := range p.operations {
		line := showLine{Name: operation.Name, Status: statusPending, Tag: operation.Tag}
		if record, ok := first[operation.Name]; ok {
			line.Status, line.ProcessedAt = statusProcessed, formatTime(record)
		}
		lines = append(lines, line)
	}

	return lines, nil
}

func formatTime(record row) string {
	if record.ProcessedAt == nil {
		return ""
	}

	return record.ProcessedAt.Format("2006-01-02 15:04:05")
}
