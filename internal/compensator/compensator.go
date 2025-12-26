package compensator

import (
	"context"
	"errors"
	"log/slog"
)

type Compensator struct {
	rollbacks []func(ctx context.Context) error
	success   bool
}

func NewCompensator(initialCapacity int) *Compensator {
	if initialCapacity < 0 {
		slog.Warn("initial capacity cannot be negative")
		initialCapacity = 0
	}
	return &Compensator{
		rollbacks: make([]func(ctx context.Context) error, 0, initialCapacity),
	}
}

func (c *Compensator) AddRollback(rollback func(ctx context.Context) error) {
	if rollback == nil {
		slog.Error("tried to add nil rollback function")
		return
	}
	c.rollbacks = append(c.rollbacks, rollback)
}

func (c *Compensator) ExecuteRollbacks(ctx context.Context) error {
	if c.success {
		return nil
	}
	var allErrors error
	rollbackCtx := context.WithoutCancel(ctx)
	for i := len(c.rollbacks) - 1; i >= 0; i-- {
		if err := c.rollbacks[i](rollbackCtx); err != nil {
			allErrors = errors.Join(allErrors, err)
			continue
		}
	}
	c.rollbacks = nil
	return allErrors
}

func (c *Compensator) SetSuccess() {
	c.success = true
}
