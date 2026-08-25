package lighting

import (
	"testing"

	"runwayguard/internal/runway"
)

func TestLightingSceneAcknowledgement(t *testing.T) {
	circuit := runway.NewCircuit(map[string]int{"18": 100})
	scenes := NewScenes(NewBudget(circuit), nil)
	scene, err := scenes.Request("18", "18", "medium", 50, 25)
	if err != nil {
		t.Fatal(err)
	}
	acknowledged, err := scenes.Acknowledge("18", "18", scene.CommandID, scene.Revision, scene.Epoch)
	if err != nil {
		t.Fatal(err)
	}
	if !acknowledged.Ready {
		t.Fatal("lighting scene acknowledgement was not retained")
	}
}

func TestLightingCodecRejectsShortPacket(t *testing.T) {
	if _, err := (Codec{}).Decode([]byte{1, 2, 3}); err == nil {
		t.Fatal("short lighting packet was accepted")
	}
}
