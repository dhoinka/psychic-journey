package firestore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"reflect"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

type Client struct {
	client *firestore.Client
}

func NewFirestoreClient(ctx context.Context) (*Client, error) {
	client, err := firestore.NewClient(ctx, os.Getenv("GCP_PROJECT_ID"))
	if err != nil {
		slog.ErrorContext(ctx, "Firestore: Client initialization failed", "error", err)
		return nil, err
	}
	return &Client{client: client}, nil
}

func (f *Client) Close() error {
	return f.client.Close()
}

func (f *Client) GetDocument(ctx context.Context, collection string, docID string, destination any) error {
	slog.InfoContext(ctx, "Firestore: Getting document", "collection", collection, "docID", docID)
	docRef := f.client.Collection(collection).Doc(docID)
	doc, err := docRef.Get(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to get", "path", docRef.Path, "error", err)
		return err
	}
	if err := doc.DataTo(destination); err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to decode", "path", docRef.Path, "error", err)
		return err
	}
	return nil
}

func (f *Client) ListDocuments(ctx context.Context, collection string, destination any) error {
	slog.InfoContext(ctx, "Firestore: Listing documents", "collection", collection)
	collectionRef := f.client.Collection(collection)
	if err := listDocuments(ctx, collectionRef, destination); err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to list", "path", collectionRef.Path, "error", err)
		return err
	}
	return nil
}

func (f *Client) GetSubcollectionDocuments(ctx context.Context, parentCollection string, parentDocID string, subcollection string, destination any) error {
	slog.InfoContext(ctx, "Firestore: Getting subcollection documents", "parentCollection", parentCollection, "parentDocID", parentDocID, "subcollection", subcollection)
	collection := f.client.Collection(parentCollection).Doc(parentDocID).Collection(subcollection)
	if err := listDocuments(ctx, collection, destination); err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to list subcollection", "path", collection.Path, "error", err)
		return err
	}
	return nil
}

func listDocuments(ctx context.Context, collection *firestore.CollectionRef, destination any) error {
	destinationValue := reflect.ValueOf(destination)
	if destinationValue.Kind() != reflect.Pointer || destinationValue.IsNil() || destinationValue.Elem().Kind() != reflect.Slice {
		return fmt.Errorf("destination must be a non-nil pointer to a slice")
	}

	iter := collection.Documents(ctx)
	defer iter.Stop()

	destinationSlice := destinationValue.Elem()
	result := reflect.MakeSlice(destinationSlice.Type(), 0, 0)
	elementType := destinationSlice.Type().Elem()
	for {
		doc, err := iter.Next()
		if err != nil {
			if errors.Is(err, iterator.Done) {
				break
			}
			return err
		}

		var element reflect.Value
		var decodeTarget reflect.Value
		if elementType.Kind() == reflect.Pointer {
			element = reflect.New(elementType.Elem())
			decodeTarget = element
		} else {
			decodeTarget = reflect.New(elementType)
			element = decodeTarget.Elem()
		}
		if err := doc.DataTo(decodeTarget.Interface()); err != nil {
			return err
		}
		result = reflect.Append(result, element)
	}

	destinationSlice.Set(result)
	return nil
}

func (f *Client) CountSubcollectionDocuments(ctx context.Context, parentCollection string, parentDocID string, subcollection string) (int64, error) {
	collectionRef := f.client.Collection(parentCollection).Doc(parentDocID).Collection(subcollection)
	slog.InfoContext(ctx, "Firestore: Counting subcollection documents", "path", collectionRef.Path)
	result, err := collectionRef.NewAggregationQuery().WithCount("count").Get(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to count subcollection", "path", collectionRef.Path, "error", err)
		return 0, err
	}

	count, ok := result.Data()["count"].(int64)
	if !ok {
		err := fmt.Errorf("invalid analytics count result")
		slog.ErrorContext(ctx, "Firestore: Failed to decode count", "path", collectionRef.Path, "error", err)
		return 0, err
	}
	return count, nil
}

func (f *Client) CreateDocument(ctx context.Context, collection string, docID string, data any) error {
	docRef := f.client.Collection(collection).Doc(docID)
	slog.InfoContext(ctx, "Firestore: Creating document", "path", docRef.Path)
	_, err := docRef.Create(ctx, data)
	if err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to create", "path", docRef.Path, "error", err)
		return err
	}
	return nil
}

func (f *Client) CreateSubcollectionDocument(
	ctx context.Context,
	parentCollection string,
	parentDocID string,
	subcollection string,
	docID string,
	data any,
) error {
	docRef := f.client.Collection(parentCollection).Doc(parentDocID).Collection(subcollection).Doc(docID)
	slog.InfoContext(ctx, "Firestore: Creating subcollection document", "path", docRef.Path)
	_, err := docRef.Create(ctx, data)
	if err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to create in subcollection", "path", docRef.Path, "error", err)
		return err
	}
	return nil
}

func (f *Client) UpdateDocument(ctx context.Context, collection string, docID string, fields map[string]any) error {
	docRef := f.client.Collection(collection).Doc(docID)
	slog.InfoContext(ctx, "Firestore: Updating document", "path", docRef.Path)
	updates := make([]firestore.Update, 0, len(fields))
	for path, value := range fields {
		updates = append(updates, firestore.Update{Path: path, Value: value})
	}
	_, err := docRef.Update(ctx, updates)
	if err != nil {
		slog.ErrorContext(ctx, "Firestore: Failed to update", "path", docRef.Path, "error", err)
		return err
	}
	return nil
}

func (f *Client) MoveTask(ctx context.Context, from, to, id string) error {
	source := f.client.Collection(from).Doc(id)
	target := f.client.Collection(to).Doc(id)
	return f.client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		doc, err := tx.Get(source)
		if err != nil {
			return err
		}
		if err := tx.Create(target, doc.Data()); err != nil {
			return err
		}
		return tx.Delete(source)
	})
}

func (f *Client) MutateTask(ctx context.Context, collection, docID string, change func(*handler.Task) error) (handler.Task, error) {
	ref := f.client.Collection(collection).Doc(docID)
	var result handler.Task
	err := f.client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		doc, err := tx.Get(ref)
		if err != nil {
			return err
		}
		var task handler.Task
		if err := doc.DataTo(&task); err != nil {
			return err
		}
		if err := change(&task); err != nil {
			return err
		}
		task.SortDate = task.DateKey()
		result = task
		return tx.Update(ref, []firestore.Update{
			{Path: "title", Value: task.Title},
			{Path: "list_id", Value: task.ListID},
			{Path: "due_date", Value: task.DueDate},
			{Path: "sort_date", Value: task.SortDate},
			{Path: "completed", Value: task.Completed},
			{Path: "subtasks", Value: task.Subtasks},
			{Path: "updated_at", Value: task.UpdatedAt},
		})
	})
	if err != nil {
		return handler.Task{}, err
	}
	return result, nil
}

func (f *Client) DeleteTrashedTask(ctx context.Context, collection, id string) error {
	_, err := f.client.Collection(collection).Doc(id).Delete(ctx)
	return err
}

// Read and delete each page in one transaction so concurrent restores
// serialize with deletion. A retry after a partial failure is safe.
func (f *Client) EmptyTrash(ctx context.Context, collection string) error {
	const batchSize = 100
	query := f.client.Collection(collection).Select().Limit(batchSize)
	for {
		var count int
		err := f.client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			docs, err := tx.Documents(query).GetAll()
			if err != nil {
				return err
			}
			count = len(docs)
			for _, doc := range docs {
				if err := tx.Delete(doc.Ref); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || count < batchSize {
			return err
		}
	}
}
