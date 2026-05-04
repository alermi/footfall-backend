package camerastatus

import (
	"sync"
	"time"
)

type State int

const idleTimeout = 20 * time.Minute

const (
	StatusDisconnected State = iota
	StatusConnected
	StatusFetchError
	StatusUnknown
	StatusIdle
)

type CameraStatus struct {
	CameraID    uint
	State       State
	LastUpdated time.Time
}

type CameraStatusMap struct {
	statusMap map[uint]CameraStatus
	mu        sync.RWMutex
}

func NewCameraStatusMap() *CameraStatusMap {
	return &CameraStatusMap{
		statusMap: map[uint]CameraStatus{},
		mu:        sync.RWMutex{},
	}
}
func (c *CameraStatusMap) Set(cameraID uint, state State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.statusMap[cameraID] = CameraStatus{
		CameraID:    cameraID,
		State:       state,
		LastUpdated: time.Now(),
	}
}

func (c *CameraStatusMap) Remove(cameraID uint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.statusMap, cameraID)
}

func (c *CameraStatusMap) Get(cameraID uint) (CameraStatus, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	status, ok := c.statusMap[cameraID]
	if !ok {
		return CameraStatus{}, false
	}
	status = checkIdle(status)
	return status, true
}

func checkIdle(status CameraStatus) CameraStatus {
	if time.Since(status.LastUpdated) > idleTimeout {
		return CameraStatus{
			CameraID:    status.CameraID,
			State:       StatusIdle,
			LastUpdated: status.LastUpdated,
		}
	}
	return status
}

func (c *CameraStatusMap) GetAll() []CameraStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cameraStatuses := make([]CameraStatus, 0, len(c.statusMap))
	for _, status := range c.statusMap {
		status = checkIdle(status)
		cameraStatuses = append(cameraStatuses, status)
	}
	return cameraStatuses
}
