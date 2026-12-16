package afterwait

import (
	"context"
	"errors"
	"testing"
)

func TestRegisterRunOrderAndFirstError(t *testing.T) {
	ctx := With(context.Background())
	if !Has(ctx) {
		t.Fatal("Has(With(ctx)) = false; want true")
	}
	first := errors.New("first")
	var order []string
	Register(ctx, func() error {
		order = append(order, "a")
		return first
	})
	Register(ctx, nil)
	Register(ctx, func() error {
		order = append(order, "b")
		return errors.New("second")
	})

	err := Run(ctx)
	if !errors.Is(err, first) {
		t.Fatalf("Run error = %v; want %v", err, first)
	}
	if len(order) != 2 || order[0] != "a" || order[1] != "b" {
		t.Fatalf("hook order = %v; want [a b]", order)
	}
	if err := Run(ctx); err != nil {
		t.Fatalf("second Run = %v; want nil (hooks cleared)", err)
	}
}

func TestRegisterWithoutWithIsNoop(t *testing.T) {
	ctx := context.Background()
	if Has(ctx) {
		t.Fatal("Has(background) = true; want false")
	}
	Register(ctx, func() error {
		t.Fatal("hook ran without registry")
		return nil
	})
	if err := Run(ctx); err != nil {
		t.Fatalf("Run without registry = %v; want nil", err)
	}
}
