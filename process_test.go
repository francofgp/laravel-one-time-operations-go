package onetime_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	onetime "github.com/francofgp/laravel-one-time-operations-go"
)

const (
	fooBar   = "2015_10_21_072800_foo_bar_operation"
	narfPuit = "2015_10_21_072801_narf_puit_operation"
	nullTag  = "2015_10_21_072802_null_tag_operation"
)

func pushed(t *testing.T, fake *queuetest.Fake, want ...string) {
	t.Helper()
	var got []string
	for _, job := range fake.Pushed[onetime.ProcessOperation]() {
		got = append(got, job.Job.Name+"@"+job.Queue)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("pushed %v, want %v", got, want)
	}
}

func TestProcessWithNothingPending(t *testing.T) {
	client := newApp(t, nil)

	client.Command("operations:process").AssertSuccessful().AssertErrorOutputContains("No operations to process.")
}

func TestProcessDispatchesPendingOperationsToTheQueueAndRecordsThem(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(narfPuit), r.operation(fooBar, queued("foobar"))})
	fake := queuetest.New(client)

	client.Command("operations:process").
		AssertSuccessful().
		AssertErrorOutputContains("Processing operations.").
		AssertOutputContains(fooBar).
		AssertOutputContains(narfPuit).
		AssertErrorOutputContains("Processing finished.")

	pushed(t, fake, fooBar+"@foobar", narfPuit+"@default")
	client.AssertDatabaseHas("operations", db.Values{"name": fooBar, "dispatched": "async"})
	client.AssertDatabaseHas("operations", db.Values{"name": narfPuit, "dispatched": "async"})
	if ran := r.names(); len(ran) != 0 {
		t.Fatalf("queued operations ran in the command: %v", ran)
	}

	client.Command("operations:process").AssertSuccessful().AssertErrorOutputContains("No operations to process.")
	client.AssertDatabaseCount("operations", 2)
}

func TestProcessRunsSyncOperationsRightAway(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)})

	client.Command("operations:process").AssertSuccessful()

	if ran := r.names(); !slices.Equal(ran, []string{fooBar}) {
		t.Fatalf("ran %v", ran)
	}
	client.AssertDatabaseHas("operations", db.Values{"name": fooBar, "dispatched": "sync"})
}

func TestTheSyncAndAsyncFlagsOverrideTheOperation(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar), r.operation(narfPuit, runSync)})

	client.Command("operations:process --sync --async").
		AssertFailed().
		AssertErrorOutputContains("Abort! Process either with --sync or --async.")
	client.AssertDatabaseEmpty("operations")

	client.Command("operations:process --sync").AssertSuccessful()
	if ran := r.names(); !slices.Equal(ran, []string{fooBar, narfPuit}) {
		t.Fatalf("ran %v", ran)
	}
	client.AssertDatabaseHas("operations", db.Values{"name": fooBar, "dispatched": "sync"})

	fake := queuetest.New(client)

	client.Command("operations:process "+narfPuit+" --async --queue=foobar", laraveltest.Answer("Operation was processed before. Process it again?", "yes")).
		AssertSuccessful().
		AssertErrorOutputContains("Processing operation " + narfPuit + ".")
	pushed(t, fake, narfPuit+"@foobar")
	client.AssertDatabaseHas("operations", db.Values{"name": narfPuit, "dispatched": "async"})
	client.AssertDatabaseCount("operations", 3)
}

func TestTheQueueFlagOverridesTheOperationsQueue(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, queued("narfpuit"))})
	fake := queuetest.New(client)

	client.Command("operations:process --queue=foobar").AssertSuccessful()

	pushed(t, fake, fooBar+"@foobar")
}

func TestProcessingOneOperationByName(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync), r.operation(narfPuit, runSync)})

	client.Command("operations:process " + fooBar + ".php").AssertSuccessful().AssertErrorOutputContains("Processing finished.")
	if ran := r.names(); !slices.Equal(ran, []string{fooBar}) {
		t.Fatalf("ran %v", ran)
	}
	client.Command("operations:process " + narfPuit + ".go").AssertSuccessful()
	if ran := r.names(); !slices.Equal(ran, []string{fooBar, narfPuit}) {
		t.Fatalf("ran %v", ran)
	}

	client.Command("operations:process "+fooBar, laraveltest.Answer("Operation was processed before. Process it again?", "no")).
		AssertSuccessful().
		AssertErrorOutputContains("Operation aborted.")
	client.AssertDatabaseCount("operations", 2)

	client.Command("operations:process "+fooBar, laraveltest.Answer("Operation was processed before. Process it again?", "yes")).
		AssertSuccessful()
	if ran := r.names(); !slices.Equal(ran, []string{fooBar, narfPuit, fooBar}) {
		t.Fatalf("ran %v", ran)
	}
	client.AssertDatabaseCount("operations", 3)

	client.Command("operations:process 2015_10_21_072800_missing").
		AssertFailed().
		AssertErrorOutputContains("Operation 2015_10_21_072800_missing does not exist.")
}

func TestTheTestFlagDoesNotRecordTheOperation(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)})

	client.Command("operations:process --test").
		AssertSuccessful().
		AssertErrorOutputContains("Testmode! Operation won't be tagged as `processed`.").
		AssertErrorOutputContains("Processing operations.").
		AssertOutputContains(fooBar).
		AssertErrorOutputContains("Processing finished.")

	client.AssertDatabaseEmpty("operations")
	client.Command("operations:process --test").AssertSuccessful()
	if ran := r.names(); len(ran) != 2 {
		t.Fatalf("ran %v, want the operation twice", ran)
	}
}

func TestProcessingWithTags(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{
		r.operation(fooBar, runSync, tagged("foobar")),
		r.operation(narfPuit, runSync, tagged("narfpuit")),
		r.operation(nullTag, runSync),
	})

	client.Command("operations:process --test --tag=").AssertFailed().AssertErrorOutputContains("Abort! Do not provide empty tags!")
	client.Command("operations:process --test --tag=narfpuit --tag=").AssertFailed().AssertErrorOutputContains("Abort! Do not provide empty tags!")

	client.Command("operations:process --test --tag=awesome").AssertSuccessful().AssertErrorOutputContains("No operations to process.")

	client.Command("operations:process --test --tag=foobar").
		AssertSuccessful().
		AssertErrorOutputContains("Processing operations with tags (foobar).").
		AssertOutputContains(fooBar).
		AssertOutputMissing(narfPuit).
		AssertOutputMissing(nullTag)

	client.Command("operations:process --test --tag=narfpuit --tag=foobar").
		AssertSuccessful().
		AssertErrorOutputContains("Processing operations with tags (narfpuit,foobar).").
		AssertOutputContains(fooBar).
		AssertOutputContains(narfPuit).
		AssertOutputMissing(nullTag)

	client.Command("operations:process --test").
		AssertSuccessful().
		AssertOutputContains(fooBar).
		AssertOutputContains(narfPuit).
		AssertOutputContains(nullTag)
}

func TestAFailingSyncOperationStopsProcessingAndIsNotRecorded(t *testing.T) {
	var r recorder
	broken := onetime.Operation{Name: fooBar, Sync: true, Process: func(context.Context) error { return errors.New("the API is down") }}
	client := newApp(t, []onetime.Operation{broken, r.operation(narfPuit, runSync)})

	client.Command("operations:process").AssertFailed().AssertErrorOutputContains("the API is down").AssertOutputContains(fooBar + " FAIL")

	client.AssertDatabaseEmpty("operations")
	if ran := r.names(); len(ran) != 0 {
		t.Fatalf("ran %v after a failure", ran)
	}
}

func TestTheIsolatedFlagSkipsWhileAnotherProcessRuns(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)})

	lock := cache.Lock("framework/command-operations:process", time.Minute)
	if acquired, err := lock.Acquire(client.Context()); err != nil || !acquired {
		t.Fatalf("couldn't take the lock: %v", err)
	}
	client.Command("operations:process --isolated").
		AssertSuccessful().
		AssertErrorOutputContains("The [operations:process] command is already running.")
	client.AssertDatabaseEmpty("operations")

	if _, err := lock.Release(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Command("operations:process --isolated").AssertSuccessful()
	client.AssertDatabaseCount("operations", 1)
}

func TestTheJobRunsTheOperation(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar)})

	client.Attempt(onetime.ProcessOperation{Name: fooBar}).AssertSucceeded()
	if ran := r.names(); !slices.Equal(ran, []string{fooBar}) {
		t.Fatalf("ran %v", ran)
	}

	client.Attempt(onetime.ProcessOperation{Name: "2015_10_21_072800_missing"}).AssertFailed()
}

func TestProcessRecordsWhenEachRunHappened(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)})
	start := time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC)
	client.TravelTo(start)

	client.Command("operations:process").AssertSuccessful()
	client.Travel(time.Hour)
	client.Command("operations:process "+fooBar, laraveltest.Answer("Operation was processed before. Process it again?", "yes")).AssertSuccessful()

	times, err := db.Table("operations").OrderBy("id").Pluck[time.Time](client.Context(), "processed_at")
	if err != nil {
		t.Fatal(err)
	}
	if len(times) != 2 || !times[0].Equal(start) || !times[1].Equal(start.Add(time.Hour)) {
		t.Fatalf("processed_at is %v, want %v and an hour later", times, start)
	}
	client.Command("operations:show").AssertSuccessful().AssertOutputContains("2015-10-21 07:28:00").AssertOutputMissing("08:28:00")
}

func TestProcessingADisposedOperationByNameFails(t *testing.T) {
	client := newApp(t, nil)
	if err := db.Table("operations").Insert(client.Context(), db.Values{"name": fooBar, "dispatched": "sync", "processed_at": time.Now()}); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:process " + fooBar).AssertFailed().AssertErrorOutputContains("Operation " + fooBar + " does not exist.")
}

func TestRunningAProcessedOperationAgainWithoutAnAnswerAborts(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)})

	client.Command("operations:process").AssertSuccessful()
	client.Command("operations:process -n " + fooBar).AssertSuccessful().AssertErrorOutputContains("Operation aborted.")

	client.AssertDatabaseCount("operations", 1)
}

func TestTheIsolatedFlagKeepsTheCommandsError(t *testing.T) {
	broken := onetime.Operation{Name: fooBar, Sync: true, Process: func(context.Context) error { return errors.New("the API is down") }}
	client := newApp(t, []onetime.Operation{broken})

	client.Command("operations:process --isolated").AssertFailed().AssertErrorOutputContains("the API is down")

	if locked, err := cache.Lock("framework/command-operations:process", time.Minute).IsLocked(client.Context()); err != nil || locked {
		t.Fatalf("the lock is still held (%v)", err)
	}
}

func TestTheIsolatedFlagCanExitWithAStatus(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)})
	lock := cache.Lock("framework/command-operations:process", time.Minute)
	if acquired, err := lock.Acquire(client.Context()); err != nil || !acquired {
		t.Fatalf("couldn't take the lock: %v", err)
	}

	client.Command("operations:process --isolated=12").
		AssertExitCode(12).
		AssertErrorOutputContains("The [operations:process] command is already running.")
	client.Command("operations:process --isolated=true").AssertSuccessful()
	client.Command("operations:process --isolated=maybe").AssertExitCode(2)

	if _, err := lock.Release(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Command("operations:process --isolated=12").AssertSuccessful()
	client.AssertDatabaseCount("operations", 1)
}

func TestMistakesOnTheCommandLineAreNotReported(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)})

	client.Command("operations:process --sync --async").AssertExitCode(1).AssertErrorOutputContains("Abort! Process either with --sync or --async.")
	client.Command("operations:process --tag=").AssertExitCode(1)
	client.Command("operations:process 2015_10_21_072800_missing").AssertExitCode(1)
	client.Command("operations:show stuff").AssertExitCode(1)
	client.Command("operations:make 123").AssertExitCode(1)

	client.AssertNothingReported()
}

func TestAFailingOperationIsReported(t *testing.T) {
	down := errors.New("the API is down")
	broken := onetime.Operation{Name: fooBar, Sync: true, Process: func(context.Context) error { return down }}
	client := newApp(t, []onetime.Operation{broken})

	client.Command("operations:process").AssertExitCode(1)

	client.AssertReported(down)
}
