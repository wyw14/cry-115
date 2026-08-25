package lighting_test

import (
	"sync"
	"testing"

	"runwayguard/internal/lighting"
	"runwayguard/internal/runway"
)

func TestConcurrentRunwayScenesCannotOverbookCircuit(t *testing.T) {
	circuit := runway.NewCircuit(map[string]int{"18": 100})
	scenes := lighting.NewScenes(lighting.NewBudget(circuit), nil)
	start := make(chan struct{})
	var wait sync.WaitGroup
	results := make(chan error, 20)
	for index := 0; index < 20; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			end := "18"
			if index%2 == 1 {
				end = "36"
			}
			_, err := scenes.Request("18", end, "high", 90, 60)
			results <- err
		}(index)
	}
	close(start)
	wait.Wait()
	close(results)
	for range results {
	}
	if circuit.Used("18") > circuit.Capacity("18") {
		t.Fatalf("circuit usage %d exceeds capacity %d", circuit.Used("18"), circuit.Capacity("18"))
	}
	if len(circuit.Reservations("18")) > 1 {
		t.Fatalf("retained %d end reservations above the shared budget", len(circuit.Reservations("18")))
	}
}
