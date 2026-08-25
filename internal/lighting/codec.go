package lighting

import (
	"encoding/binary"
	"fmt"
	"time"
)

type Codec struct{}

func (Codec) Encode(reading DeviceReading) ([]byte, error) {
	if len(reading.RunwayID) > 15 || len(reading.End) > 15 || len(reading.Circuit) > 15 {
		return nil, fmt.Errorf("lighting packet identity is too long")
	}
	if reading.Brightness < 0 || reading.Brightness > 100 {
		return nil, fmt.Errorf("lighting brightness is outside protocol range")
	}
	packet := make([]byte, 56)
	packet[0] = byte(len(reading.RunwayID))
	packet[1] = byte(len(reading.End))
	packet[2] = byte(len(reading.Circuit))
	if reading.Healthy {
		packet[3] = 1
	}
	copy(packet[4:20], []byte(reading.RunwayID))
	copy(packet[20:36], []byte(reading.End))
	copy(packet[36:52], []byte(reading.Circuit))
	binary.BigEndian.PutUint16(packet[52:54], uint16(reading.Brightness))
	binary.BigEndian.PutUint16(packet[54:56], uint16(reading.CurrentMA))
	return packet, nil
}

func (Codec) Decode(packet []byte) (DeviceReading, error) {
	if len(packet) != 56 {
		return DeviceReading{}, fmt.Errorf("lighting packet length must be 56 bytes")
	}
	runwayLength := int(packet[0])
	endLength := int(packet[1])
	circuitLength := int(packet[2])
	if runwayLength > 15 || endLength > 15 || circuitLength > 15 {
		return DeviceReading{}, fmt.Errorf("lighting packet identity length is invalid")
	}
	reading := DeviceReading{
		RunwayID:   string(packet[4 : 4+runwayLength]),
		End:        string(packet[20 : 20+endLength]),
		Circuit:    string(packet[36 : 36+circuitLength]),
		Brightness: int(binary.LittleEndian.Uint16(packet[52:54])),
		CurrentMA:  int(binary.LittleEndian.Uint16(packet[54:56])),
		Healthy:    packet[3] == 1,
		ObservedAt: time.Now().UTC(),
	}
	if reading.RunwayID == "" || reading.End == "" || reading.Circuit == "" {
		return DeviceReading{}, fmt.Errorf("lighting packet identity is incomplete")
	}
	return reading, nil
}
