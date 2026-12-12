package onetime_test

import (
	"testing"

	"go.laravel.com/db"

	onetime "github.com/francofgp/laravel-one-time-operations-go"
)

func TestShowListsEveryStatus(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync, tagged("foobar")), r.operation(narfPuit, runSync)})

	client.Command("operations:show").AssertSuccessful().
		AssertOutputContains(fooBar).AssertOutputContains(narfPuit).AssertOutputContains("PENDING").AssertOutputContains("foobar")

	client.Command("operations:process " + fooBar).AssertSuccessful()
	if err := db.Table("operations").Insert(client.Context(), db.Values{"name": nullTag, "dispatched": "sync", "processed_at": "2015-10-21 07:28:00"}); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:show").AssertSuccessful().
		AssertOutputContains(fooBar).AssertOutputContains("PROCESSED").
		AssertOutputContains(narfPuit).AssertOutputContains("PENDING").
		AssertOutputContains(nullTag).AssertOutputContains("DISPOSED")

	client.Command("operations:show disposed").AssertSuccessful().
		AssertOutputContains(nullTag).AssertOutputMissing(fooBar).AssertOutputMissing(narfPuit)
	client.Command("operations:show processed").AssertSuccessful().
		AssertOutputContains(fooBar).AssertOutputMissing(nullTag).AssertOutputMissing(narfPuit)
	client.Command("operations:show PENDING").AssertSuccessful().
		AssertOutputContains(narfPuit).AssertOutputMissing(nullTag).AssertOutputMissing(fooBar)
	client.Command("operations:show pending disposed").AssertSuccessful().
		AssertOutputContains(narfPuit).AssertOutputContains(nullTag).AssertOutputMissing(fooBar)

	client.Command("operations:show stuff").AssertFailed().
		AssertErrorOutputContains("Given filter is not valid. Allowed filters: pending|processed|disposed.")
}

func TestShowWithoutOperations(t *testing.T) {
	client := newApp(t, nil)

	client.Command("operations:show").AssertSuccessful().AssertErrorOutputContains("No operations found.")
}

func TestShowWithAFilterThatMatchesNothing(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar)})

	client.Command("operations:show disposed").AssertSuccessful().AssertErrorOutputContains("No operations found.").AssertOutputMissing(fooBar)
}

func TestShowARowWithoutAProcessingTime(t *testing.T) {
	client := newApp(t, nil)
	if err := db.Table("operations").Insert(client.Context(), db.Values{"name": nullTag, "dispatched": "sync", "processed_at": nil}); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:show").AssertSuccessful().AssertOutputContains(nullTag).AssertOutputContains("DISPOSED")
}
