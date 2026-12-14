package ledger

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNopCache(t *testing.T) {
	c := NopCache{}
	_, hit, err := c.Get(context.Background(), "k")
	if err != nil || hit {
		t.Fatalf("hit=%v err=%v", hit, err)
	}
	if err := c.Set(context.Background(), "k", []byte("v"), time.Second); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteByUser(context.Background(), uuid.New()); err != nil {
		t.Fatal(err)
	}
}
