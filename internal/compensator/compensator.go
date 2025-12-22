package compensator

import "errors"

type Compensator struct {
	rollbacks []func() error
	success   bool
}

func NewCompensator(initialCapacity int) *Compensator {
	return &Compensator{
		rollbacks: make([]func() error, 0, initialCapacity),
	}
}

func (c *Compensator) AddRollback(rollback func() error) {
	c.rollbacks = append(c.rollbacks, rollback)
}

func (c *Compensator) ExecuteRollbacks() error {
	if c.success {
		return nil
	}
	var err error
	for i := len(c.rollbacks) - 1; i >= 0; i-- {
		err = errors.Join(err, c.rollbacks[i]())
	}
	return err
}

func (c *Compensator) SetSuccess() {
	c.success = true
}
