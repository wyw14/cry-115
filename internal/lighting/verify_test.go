package lighting_test

import (
	"testing"

	"runwayguard/internal/lighting"
)

func TestLampPacketDecodesBrightnessConsistently(t *testing.T) {
	controller := lighting.NewController(nil)
	packet, err := controller.EncodeTarget("36", "36", "entry", 80, 2048, true)
	if err != nil {
		t.Fatal(err)
	}
	reading, err := controller.ApplyPacket(packet)
	if err != nil {
		t.Fatal(err)
	}
	if reading.Brightness != 80 {
		t.Fatalf("decoded brightness %d does not match target 80", reading.Brightness)
	}
	if reading.CurrentMA != 2048 {
		t.Fatalf("decoded current %d does not match field value 2048", reading.CurrentMA)
	}
}

