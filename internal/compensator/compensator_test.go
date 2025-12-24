package compensator

import (
	"errors"
	"testing"
	"time"
)

func TestCompensatorBaseCase(t *testing.T) {
	functionCalled := false
	comp := NewCompensator(1)
	comp.AddRollback(func() error {
		functionCalled = true
		return nil
	})
	if len(comp.rollbacks) != 1 {
		t.Errorf("Rollbacks length not 1")
	}
	comp.ExecuteRollbacks()
	if !functionCalled {
		t.Errorf("Function not called")
	}
	if len(comp.rollbacks) != 0 {
		t.Errorf("Rollbacks not empty")
	}
}

func TestCompensatorWithError(t *testing.T) {
	functionCalled := false
	comp := NewCompensator(1)
	comp.AddRollback(func() error {
		functionCalled = true
		return errors.New("error")
	})
	comp.ExecuteRollbacks()
	if !functionCalled {
		t.Errorf("Function not called")
	}
	if len(comp.rollbacks) != 1 {
		t.Errorf("Rollbacks with error got emptied")
	}
	if comp.ExecuteRollbacks() == nil {
		t.Errorf("ExecuteRollbacks should return an error")
	}
}

func TestEmptyCompensatorDoesNotReturnError(t *testing.T) {
	comp := NewCompensator(0)
	if comp.ExecuteRollbacks() != nil {
		t.Errorf("ExecuteRollbacks should return nil")
	}
}

func TestCompensatorWithSuccessDoesNotReturnError(t *testing.T) {
	comp := NewCompensator(1)
	comp.SetSuccess()
	if comp.ExecuteRollbacks() != nil {
		t.Errorf("ExecuteRollbacks should return nil")
	}
}

func TestCompensatorSetSuccessDoesNotExecuteRollbacks(t *testing.T) {
	functionCalled := false
	comp := NewCompensator(1)
	comp.AddRollback(func() error {
		functionCalled = true
		return nil
	})
	comp.SetSuccess()
	if comp.ExecuteRollbacks() != nil {
		t.Errorf("ExecuteRollbacks should return nil")
	}
	if functionCalled {
		t.Errorf("Function should not have been called")
	}

}

func TestCompensatorWithMultipleSuccessfulRollbacks(t *testing.T) {
	var function1CalledTimestamp, function2CalledTimestamp, function3CalledTimestamp time.Time

	comp := NewCompensator(1)
	comp.AddRollback(func() error {
		function1CalledTimestamp = time.Now()
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	comp.AddRollback(func() error {
		function2CalledTimestamp = time.Now()
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	comp.AddRollback(func() error {
		function3CalledTimestamp = time.Now()
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	comp.ExecuteRollbacks()
	if function1CalledTimestamp.Before(function2CalledTimestamp) {
		t.Errorf("Function 1 should have been called after function 2")
	}
	if function2CalledTimestamp.Before(function3CalledTimestamp) {
		t.Errorf("Function 2 should have been called after function 3")
	}

}
