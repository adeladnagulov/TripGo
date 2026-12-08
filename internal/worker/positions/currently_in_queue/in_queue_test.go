package currentlyinqueue

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestInQueue_OldTaskDoesNotAffectNewTask(t *testing.T) {
	q := NewInQueue()

	tripID := uuid.New()
	oldTaskID := uuid.New()
	newTaskID := uuid.New()

	assert.True(t, q.TryAdd(tripID, oldTaskID))

	q.Cancel(tripID)

	assert.True(t, q.TryAdd(tripID, newTaskID))

	assert.False(t, q.IsCurrent(tripID, oldTaskID))

	q.Remove(tripID, oldTaskID)

	assert.True(t, q.IsCurrent(tripID, newTaskID))
}
