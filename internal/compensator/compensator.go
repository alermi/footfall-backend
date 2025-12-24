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
	var allErrors error
	for i := len(c.rollbacks) - 1; i >= 0; i-- {
		if err := c.rollbacks[i](); err != nil {
			allErrors = errors.Join(allErrors, err)
			continue
		}
		// Remove the rollback from the list after it has been executed
		c.rollbacks = append(c.rollbacks[:i], c.rollbacks[i+1:]...)
	}
	return allErrors
}

func (c *Compensator) SetSuccess() {
	c.success = true
}
