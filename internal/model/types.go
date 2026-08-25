package model

import "time"

type RunwayState string

const (
	RunwayOpen       RunwayState = "open"
	RunwayRestricted RunwayState = "restricted"
	RunwayClosing    RunwayState = "closing"
	RunwayClosed     RunwayState = "closed"
	RunwayInspecting RunwayState = "inspecting"
	RunwayReopening  RunwayState = "reopening"
)

type Runway struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Ends      []string     `json:"ends"`
	State     RunwayState  `json:"state"`
	Revision  uint64       `json:"revision"`
	UpdatedAt time.Time    `json:"updated_at"`
	Barrier   BarrierState `json:"barrier"`
}

type BarrierState struct {
	Incursion bool `json:"incursion"`
	Emergency bool `json:"emergency"`
}

type LightingScene struct {
	CommandID  string    `json:"command_id"`
	RunwayID   string    `json:"runway_id"`
	End        string    `json:"end"`
	Name       string    `json:"name"`
	Revision   uint64    `json:"revision"`
	Epoch      uint64    `json:"epoch"`
	Amps       int       `json:"amps"`
	Brightness int       `json:"brightness"`
	Ready      bool      `json:"ready"`
	IssuedAt   time.Time `json:"issued_at"`
	AckedAt    time.Time `json:"acked_at,omitempty"`
}

type CircuitHealth struct {
	RunwayID  string    `json:"runway_id"`
	Circuit   string    `json:"circuit"`
	Healthy   bool      `json:"healthy"`
	Reason    string    `json:"reason,omitempty"`
	Epoch     uint64    `json:"epoch"`
	UpdatedAt time.Time `json:"updated_at"`
}

type InspectionEvidence struct {
	EvidenceID string    `json:"evidence_id"`
	RunwayID   string    `json:"runway_id"`
	CycleID    string    `json:"cycle_id"`
	Zone       string    `json:"zone"`
	Result     string    `json:"result"`
	Inspector  string    `json:"inspector"`
	ObservedAt time.Time `json:"observed_at"`
}

type VehiclePresence struct {
	SessionID string    `json:"session_id"`
	VehicleID string    `json:"vehicle_id"`
	RunwayID  string    `json:"runway_id"`
	CycleID   string    `json:"cycle_id"`
	Zone      string    `json:"zone"`
	Present   bool      `json:"present"`
	SeenAt    time.Time `json:"seen_at"`
}

type Incident struct {
	ID        string    `json:"id"`
	RunwayID  string    `json:"runway_id"`
	SensorID  string    `json:"sensor_id"`
	Active    bool      `json:"active"`
	AttemptID string    `json:"attempt_id"`
	OpenedAt  time.Time `json:"opened_at"`
	ClearedAt time.Time `json:"cleared_at,omitempty"`
}

type Permit struct {
	ID        string    `json:"id"`
	RunwayID  string    `json:"runway_id"`
	Kind      string    `json:"kind"`
	Active    bool      `json:"active"`
	Reason    string    `json:"reason,omitempty"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

type WeatherSample struct {
	ID         string    `json:"id"`
	RunwayID   string    `json:"runway_id"`
	Crosswind  int       `json:"crosswind"`
	Revision   uint64    `json:"revision"`
	ObservedAt time.Time `json:"observed_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}
