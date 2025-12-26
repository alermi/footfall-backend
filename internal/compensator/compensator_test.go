package compensator

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestCompensatorBaseCase(t *testing.T) {
	functionCalled := false
	comp := NewCompensator(1)
	comp.AddRollback(func(rollbackCtx context.Context) error {
		functionCalled = true
		return nil
	})
	if len(comp.rollbacks) != 1 {
		t.Errorf("Rollbacks length not 1")
	}
	comp.ExecuteRollbacks(context.Background())
	if !functionCalled {
		t.Errorf("Function not called")
	}
	if len(comp.rollbacks) != 0 {
		t.Errorf("Rollbacks should be empty")
	}
}

func TestCompensatorWithError(t *testing.T) {
	functionCalled := false
	comp := NewCompensator(1)
	comp.AddRollback(func(rollbackCtx context.Context) error {
		functionCalled = true
		return errors.New("error")
	})
	err := comp.ExecuteRollbacks(context.Background())
	if err == nil {
		t.Errorf("ExecuteRollbacks should return error")
	}
	if !functionCalled {
		t.Errorf("Function not called")
	}
	if len(comp.rollbacks) != 0 {
		t.Errorf("Rollbacks with error should be empty")
	}
}

func TestEmptyCompensatorDoesNotReturnError(t *testing.T) {
	comp := NewCompensator(0)
	if comp.ExecuteRollbacks(context.Background()) != nil {
		t.Errorf("ExecuteRollbacks should return nil")
	}
}

func TestCompensatorWithSuccessDoesNotReturnError(t *testing.T) {
	comp := NewCompensator(1)
	comp.SetSuccess()
	if comp.ExecuteRollbacks(context.Background()) != nil {
		t.Errorf("ExecuteRollbacks should return nil")
	}
}

func TestCompensatorSetSuccessDoesNotExecuteRollbacks(t *testing.T) {
	functionCalled := false
	comp := NewCompensator(1)
	comp.AddRollback(func(rollbackCtx context.Context) error {
		functionCalled = true
		return nil
	})
	comp.SetSuccess()
	if comp.ExecuteRollbacks(context.Background()) != nil {
		t.Errorf("ExecuteRollbacks should return nil")
	}
	if functionCalled {
		t.Errorf("Function should not have been called")
	}

}

func TestCompensatorWithMultipleSuccessfulRollbacks(t *testing.T) {
	var callOrder []int

	comp := NewCompensator(1)
	comp.AddRollback(func(rollbackCtx context.Context) error {
		callOrder = append(callOrder, 1)
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	comp.AddRollback(func(rollbackCtx context.Context) error {
		callOrder = append(callOrder, 2)
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	comp.AddRollback(func(rollbackCtx context.Context) error {
		callOrder = append(callOrder, 3)
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	if err := comp.ExecuteRollbacks(context.Background()); err != nil {
		t.Errorf("ExecuteRollbacks should return no error")
	}
	//LIFO
	expectedCallOrder := []int{3, 2, 1}
	if !reflect.DeepEqual(callOrder, expectedCallOrder) {
		t.Errorf("Call order should be %v", expectedCallOrder)
	}

}
