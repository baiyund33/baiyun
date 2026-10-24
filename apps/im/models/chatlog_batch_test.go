package model

import (
	"context"
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestChatBatchConfirmedAndUnconfirmedWrites(t *testing.T) {
	for _, acknowledged := range []bool{true, false} {
		record := &ChatLog{ID: bson.NewObjectID(), Content: "original"}
		err := insertChatBatch(context.Background(), []*ChatLog{record},
			func(_ context.Context, docs []any) (*mongo.InsertManyResult, error) {
				if docs[0].(*ChatLog).CreateAt.IsZero() || !record.CreateAt.IsZero() {
					t.Fatal("must prepare a copy without mutating caller before acknowledgement")
				}
				return &mongo.InsertManyResult{Acknowledged: acknowledged, InsertedIDs: []any{record.ID}}, nil
			}, nil)
		if (err == nil) != acknowledged || record.CreateAt.IsZero() == acknowledged {
			t.Fatalf("acknowledged=%v record=%+v err=%v", acknowledged, record, err)
		}
	}
}

func TestChatBatchPartialAndUnknownFailuresNeverReconcile(t *testing.T) {
	for _, failure := range []error{
		errors.New("network result unknown"),
		mongo.BulkWriteException{WriteErrors: []mongo.BulkWriteError{{WriteError: mongo.WriteError{Code: 121}}}},
		mongo.BulkWriteException{WriteConcernError: &mongo.WriteConcernError{Code: 64}, WriteErrors: []mongo.BulkWriteError{{WriteError: mongo.WriteError{Code: 11000}}}},
	} {
		record := &ChatLog{ID: bson.NewObjectID()}
		err := insertChatBatch(context.Background(), []*ChatLog{record},
			func(context.Context, []any) (*mongo.InsertManyResult, error) { return nil, failure },
			func(context.Context, *ChatLog) (bool, error) {
				t.Fatal("must not reconcile unknown/ordinary failures")
				return false, nil
			})
		if err == nil || !record.CreateAt.IsZero() {
			t.Fatalf("unexpected success/mutation: %v", err)
		}
	}
}

func TestChatBatchDuplicateReconciliationStopsAtConflict(t *testing.T) {
	records := []*ChatLog{{ID: bson.NewObjectID()}, {ID: bson.NewObjectID()}, {ID: bson.NewObjectID()}}
	calls := 0
	conflict := errors.New("same id different content")
	err := insertChatBatch(context.Background(), records,
		func(context.Context, []any) (*mongo.InsertManyResult, error) {
			return nil, mongo.BulkWriteException{WriteErrors: []mongo.BulkWriteError{{WriteError: mongo.WriteError{Code: 11000}}}}
		}, func(_ context.Context, record *ChatLog) (bool, error) {
			calls++
			if record.ID == records[1].ID {
				return false, conflict
			}
			return false, nil
		})
	if !errors.Is(err, conflict) || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestChatBatchDuplicateReconciliationCompletesAndPreservesStoredState(t *testing.T) {
	record := &ChatLog{ID: bson.NewObjectID()}
	err := insertChatBatch(context.Background(), []*ChatLog{record},
		func(context.Context, []any) (*mongo.InsertManyResult, error) {
			return nil, mongo.BulkWriteException{WriteErrors: []mongo.BulkWriteError{{WriteError: mongo.WriteError{Code: 11000}}}}
		}, func(_ context.Context, record *ChatLog) (bool, error) { record.ReadAt = 123; return false, nil })
	if err != nil || record.ReadAt != 123 {
		t.Fatalf("stored state not preserved: %v", err)
	}
}

func TestChatBatchRejectsInvalidInputAndIncompleteResult(t *testing.T) {
	for _, records := range [][]*ChatLog{nil, {nil}, {{}}, make([]*ChatLog, 1001)} {
		err := insertChatBatch(context.Background(), records,
			func(context.Context, []any) (*mongo.InsertManyResult, error) {
				t.Fatal("invalid input reached DB")
				return nil, nil
			}, nil)
		if err == nil {
			t.Fatal("invalid input accepted")
		}
	}
	for _, result := range []*mongo.InsertManyResult{nil, {Acknowledged: true}} {
		err := insertChatBatch(context.Background(), []*ChatLog{{ID: bson.NewObjectID()}},
			func(context.Context, []any) (*mongo.InsertManyResult, error) { return result, nil }, nil)
		if err == nil {
			t.Fatal("incomplete result accepted")
		}
	}
}
