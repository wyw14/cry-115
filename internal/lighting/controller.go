package lighting

import (
	"fmt"
	"sync"
	"time"

	"runwayguard/internal/model"
)

type DeviceReading struct {
	RunwayID   string    `json:"runway_id"`
	End        string    `json:"end"`
	Circuit    string    `json:"circuit"`
	Brightness int       `json:"brightness"`
	CurrentMA  int       `json:"current_ma"`
	Healthy    bool      `json:"healthy"`
	ObservedAt time.Time `json:"observed_at"`
}

type Controller struct {
	mu       sync.RWMutex
	readings map[string]DeviceReading
	scenes   *Scenes
	codec    Codec
}

func NewController(scenes *Scenes) *Controller {
	return &Controller{readings: make(map[string]DeviceReading), scenes: scenes, codec: Codec{}}
}

func (c *Controller) ApplyPacket(packet []byte) (DeviceReading, error) {
	reading, err := c.codec.Decode(packet)
	if err != nil {
		return DeviceReading{}, err
	}
	if err := model.ValidatePercent(reading.Brightness); err != nil {
		return DeviceReading{}, fmt.Errorf("device brightness: %w", err)
	}
	key := sceneKey(reading.RunwayID, reading.End)
	c.mu.Lock()
	c.readings[key] = reading
	c.mu.Unlock()
	return reading, nil
}

func (c *Controller) EncodeTarget(runwayID, end, circuit string, brightness, currentMA int, healthy bool) ([]byte, error) {
	reading := DeviceReading{
		RunwayID:   model.NormalizeRunwayID(runwayID),
		End:        model.NormalizeEnd(end),
		Circuit:    circuit,
		Brightness: brightness,
		CurrentMA:  currentMA,
		Healthy:    healthy,
		ObservedAt: time.Now().UTC(),
	}
	return c.codec.Encode(reading)
}

func (c *Controller) Reading(runwayID, end string) (DeviceReading, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	reading, ok := c.readings[sceneKey(runwayID, end)]
	return reading, ok
}

func (c *Controller) TargetAligned(runwayID, end string) bool {
	reading, readingOK := c.Reading(runwayID, end)
	if !readingOK || c.scenes == nil {
		return false
	}
	scene, sceneOK := c.scenes.Get(runwayID, end)
	return sceneOK && reading.Healthy && reading.Brightness == scene.Brightness
}

func (c *Controller) Readings() []DeviceReading {
	c.mu.RLock()
	defer c.mu.RUnlock()
	items := make([]DeviceReading, 0, len(c.readings))
	for _, reading := range c.readings {
		items = append(items, reading)
	}
	return items
}
