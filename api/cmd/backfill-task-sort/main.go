// Command backfill-task-sort populates the task pagination index on legacy
// documents. Run after deploying writers that maintain sort_date. Reruns are safe.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	project := os.Getenv("GCP_PROJECT_ID")
	if project == "" {
		return fmt.Errorf("GCP_PROJECT_ID is required")
	}
	client, err := firestore.NewClient(ctx, project)
	if err != nil {
		return err
	}
	defer client.Close()
	iter := client.Collection("tasks").Select("due_date", "sort_date").Documents(ctx)
	defer iter.Stop()
	updated := 0
	for {
		doc, err := iter.Next()
		if errors.Is(err, iterator.Done) {
			log.Printf("Updated %d tasks", updated)
			return nil
		}
		if err != nil {
			return err
		}
		var task handler.Task
		if err := doc.DataTo(&task); err != nil {
			return err
		}
		if task.SortDate == task.DateKey() {
			continue
		}
		_, err = doc.Ref.Update(ctx, []firestore.Update{{Path: "sort_date", Value: task.DateKey()}}, firestore.LastUpdateTime(doc.UpdateTime))
		if err != nil {
			return fmt.Errorf("update %s (rerun to resume): %w", doc.Ref.ID, err)
		}
		updated++
	}
}
