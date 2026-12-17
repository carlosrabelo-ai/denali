package tray

import (
	"context"
	"errors"
	"testing"
)

func TestRunReturnsWhenCanceledFirst(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := Run(ctx, Menu{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(canceled) error = %v, want context.Canceled", err)
	}
}
