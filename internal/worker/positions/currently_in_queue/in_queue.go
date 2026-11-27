package currentlyinqueue

import (
	"sync"

	"github.com/google/uuid"
)

type InQueue struct {
	mu    sync.RWMutex
	items map[uuid.UUID]uuid.UUID
}

func NewInQueue() *InQueue {
	return &InQueue{
		items: make(map[uuid.UUID]uuid.UUID),
	}
}

func (q *InQueue) TryAdd(tripId, taskId uuid.UUID) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, ok := q.items[tripId]; ok {
		return false
	}
	q.items[tripId] = taskId
	return true
}

func (q *InQueue) IsCurrent(tripId, taskId uuid.UUID) bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	curTaskId, ok := q.items[tripId]
	return ok && curTaskId == taskId
}

func (q *InQueue) Remove(tripId, taskId uuid.UUID) {
	q.mu.Lock()
	defer q.mu.Unlock()
	curTaskId, ok := q.items[taskId]
	if !ok || curTaskId != taskId {
		return
	}
	delete(q.items, tripId)
}

func (q *InQueue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return len(q.items)
}

func (q *InQueue) Cancel(tripID uuid.UUID) {
	q.mu.Lock()
	defer q.mu.Unlock()

	delete(q.items, tripID)
}
