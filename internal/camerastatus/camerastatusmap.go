package camerastatus

import (
	"encoding/json"
	"fmt"
	"maps"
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

func (s State) name() (string, error) {
	switch s {
	case StatusDisconnected:
		return "disconnected", nil
	case StatusConnected:
		return "connected", nil
	case StatusFetchError:
		return "fetch_error", nil
	case StatusUnknown:
		return "unknown", nil
	case StatusIdle:
		return "idle", nil
	default:
		return fmt.Sprintf("State(%d)", int(s)), fmt.Errorf("tried to convert undefined state into string: %d", int(s))
	}
}
func (s State) String() string {
	name, _ := s.name()
	return name
}

func (s State) MarshalJSON() ([]byte, error) {
	val, err := s.name()
	if err != nil {
		return nil, fmt.Errorf("unknown state: %w", err)
	}
	return json.Marshal(val)
}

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

func (c *CameraStatusMap) GetAll() map[uint]CameraStatus {
	c.mu.RLock()
	cameraStatuses := maps.Clone(c.statusMap)
	c.mu.RUnlock()
	for id, status := range cameraStatuses {
		if newStatus := checkIdle(status); newStatus != status {
			cameraStatuses[id] = newStatus
		}
	}
	return cameraStatuses
}
