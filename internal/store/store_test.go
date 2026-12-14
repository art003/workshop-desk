package store

import (
	"context"
	"testing"

	"github.com/art003/workshop-desk/internal/model"

	_ "modernc.org/sqlite"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open("sqlite", "file:mem_"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestCreateAndStatus(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	ticket, err := st.Create(ctx, CreateInput{Title: "фланец", Shop: "Цех 4", Asset: "P-1", Priority: "high"})
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Number == "" || ticket.Status != model.StatusNew {
		t.Fatalf("ticket: %+v", ticket)
	}
	got, events, err := st.Get(ctx, ticket.ID)
	if err != nil || got.Number != ticket.Number || len(events) != 1 {
		t.Fatalf("get %v events=%d err=%v", got, len(events), err)
	}
	moved, err := st.SetStatus(ctx, ticket.ID, model.StatusDone, "закрыто")
	if err != nil || moved.Status != model.StatusDone {
		t.Fatalf("status %v %v", moved, err)
	}
	_, err = st.SetStatus(ctx, ticket.ID, model.StatusInProgress, "назад")
	if err == nil {
		t.Fatal("expected conflict on closed ticket")
	}
}
