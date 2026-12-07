package aiagent

import "testing"

// One batch per agent: a second start while one runs is refused; after it ends it is free again
func TestBatchLock(t *testing.T) {
	e := &Engine{}
	unlock, ok := e.lockAgent("A")
	if !ok {
		t.Fatal("the lock was not taken")
	}
	_, ok = e.lockAgent("A")
	if ok {
		t.Fatal("a second batch of the agent started")
	}
	unlockB, ok := e.lockAgent("B")
	if !ok {
		t.Fatal("another agent's batch was refused")
	}
	unlockB()
	unlock()
	unlock, ok = e.lockAgent("A")
	if !ok {
		t.Fatal("the lock was not released")
	}
	unlock()
}
