package onetime

import (
	"context"
	"fmt"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// The statuses that operations:show lists and filters by.
const (
	StatusPending   = "pending"
	StatusProcessed = "processed"
	StatusDisposed  = "disposed"
)

// showCommand is operations:show, a port of the PHP package's
// OneTimeOperationShowCommand.
type showCommand struct{ p *Package }

func (*showCommand) Name() string        { return "operations:show" }
func (*showCommand) Description() string { return "List of all one-time operations" }

func (*showCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "filter", Description: "List of filters: pending|processed|disposed", Many: true}}
}

// Line is an operation as operations:show lists it.
type Line struct {
	Name        string
	Status      string
	ProcessedAt string
	Tag         string
}

func (cmd *showCommand) Run(ctx context.Context, c *console.Console) error {
	valid := []string{StatusPending, StatusProcessed, StatusDisposed}
	filters := make([]string, 0, len(c.Args))
	for _, filter := range c.Args {
		filter = strings.ToLower(filter)
		if !slices.Contains(valid, filter) {
			return fmt.Errorf("Given filter is not valid. Allowed filters: %s.", strings.Join(valid, "|"))
		}
		filters = append(filters, filter)
	}

	lines, err := cmd.p.Lines(ctx)
	if err != nil {
		return err
	}
	if len(filters) > 0 {
		lines = slices.DeleteFunc(lines, func(line Line) bool { return !slices.Contains(filters, line.Status) })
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

// Lines returns every operation with its status: first the disposed ones
// (rows whose operation is no longer in the list), then the list's operations
// in name order, as the PHP package's operations:show does.
func (p *Package) Lines(ctx context.Context) ([]Line, error) {
	records, err := p.Records(ctx)
	if err != nil {
		return nil, err
	}
	latest := make(map[string]Record, len(records))
	var lines []Line
	for _, record := range records {
		latest[record.Name] = record
		if _, ok := p.byName[record.Name]; !ok {
			lines = append(lines, Line{Name: record.Name, Status: StatusDisposed, ProcessedAt: formatTime(record)})
		}
	}
	for _, operation := range p.operations {
		line := Line{Name: operation.Name, Status: StatusPending, Tag: operation.Tag}
		if record, ok := latest[operation.Name]; ok {
			line.Status, line.ProcessedAt = StatusProcessed, formatTime(record)
		}
		lines = append(lines, line)
	}

	return lines, nil
}

func formatTime(record Record) string {
	if record.ProcessedAt == nil {
		return ""
	}

	return record.ProcessedAt.Format("2006-01-02 15:04:05")
}
