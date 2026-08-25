package lighting

import (
	"fmt"

	"runwayguard/internal/runway"
)

type Budget struct {
	circuits *runway.Circuit
}

func NewBudget(circuits *runway.Circuit) *Budget {
	return &Budget{circuits: circuits}
}

func (b *Budget) Reserve(runwayID, end, commandID string, amps int) error {
	if b == nil || b.circuits == nil {
		return fmt.Errorf("lighting budget is not configured")
	}
	reservation := runway.CircuitReservation{
		RunwayID:  runwayID,
		End:       end,
		CommandID: commandID,
		Amps:      amps,
	}
	// Reserve performs the capacity check and the commit under a single lock on
	// the circuit so that concurrent reservations for opposite ends of the same
	// runway cannot both pass the check and oversubscribe the shared budget.
	return b.circuits.Reserve(reservation)
}

func (b *Budget) Release(runwayID, end, commandID string) bool {
	if b == nil || b.circuits == nil {
		return false
	}
	return b.circuits.Release(runwayID, end, commandID)
}

func (b *Budget) Usage(runwayID string) (used, capacity int) {
	if b == nil || b.circuits == nil {
		return 0, 0
	}
	return b.circuits.Used(runwayID), b.circuits.Capacity(runwayID)
}

func (b *Budget) Reservations(runwayID string) []runway.CircuitReservation {
	if b == nil || b.circuits == nil {
		return nil
	}
	return b.circuits.Reservations(runwayID)
}
