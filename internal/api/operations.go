package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"runwayguard/internal/model"
)

func (s *Server) listEvents(writer http.ResponseWriter, request *http.Request) {
	since := time.Time{}
	if raw := request.URL.Query().Get("since"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "invalid since timestamp")
			return
		}
		since = parsed
	}
	_, limit := PageBounds(request.URL.Query(), 100, 500)
	items := s.deps.Events.Recent(request.URL.Query().Get("runway_id"), since, limit)
	writeJSON(writer, http.StatusOK, map[string]any{"items": items, "buffered": s.deps.Events.Size()})
}

func (s *Server) listWeather(writer http.ResponseWriter, request *http.Request) {
	items := s.deps.Weather.List()
	decisions := make(map[string]any)
	for _, sample := range items {
		decision, err := s.deps.WeatherState.Evaluate(sample.RunwayID)
		if err != nil {
			decisions[sample.RunwayID] = map[string]string{"error": err.Error()}
		} else {
			decisions[sample.RunwayID] = decision
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": items, "threshold": s.deps.WeatherState.Threshold(), "decisions": decisions})
}

func (s *Server) observeWeather(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID  string `json:"runway_id"`
		Crosswind int    `json:"crosswind"`
		Minutes   int    `json:"minutes"`
		Threshold int    `json:"threshold"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	if input.Threshold > 0 {
		s.deps.WeatherState.SetThreshold(input.Threshold)
	}
	sample, err := s.deps.Weather.Observe(input.RunwayID, input.Crosswind, time.Duration(input.Minutes)*time.Minute)
	writeResult(writer, sample, err, http.StatusCreated)
}

func (s *Server) listVehicles(writer http.ResponseWriter, request *http.Request) {
	runwayID := request.URL.Query().Get("runway_id")
	cycleID := request.URL.Query().Get("cycle_id")
	vehicleID := request.URL.Query().Get("vehicle_id")
	writeJSON(writer, http.StatusOK, map[string]any{
		"active":           s.deps.Vehicles.Active(runwayID, cycleID),
		"vehicle_sessions": s.deps.VehicleIndex.Current(vehicleID),
		"heartbeats":       s.deps.Heartbeats.Status(time.Now().UTC()),
		"expired_sessions": s.deps.Heartbeats.Expired(time.Now().UTC()),
	})
}

func (s *Server) enterVehicle(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		VehicleID string `json:"vehicle_id"`
		RunwayID  string `json:"runway_id"`
		CycleID   string `json:"cycle_id"`
		Zone      string `json:"zone"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	presence, err := s.deps.Vehicles.Enter(input.VehicleID, input.RunwayID, input.CycleID, input.Zone, time.Now().UTC())
	writeResult(writer, presence, err, http.StatusCreated)
}

func (s *Server) clearVehicle(writer http.ResponseWriter, request *http.Request) {
	sessionID := chi.URLParam(request, "sessionID")
	current, ok := s.deps.VehicleIndex.BySession(sessionID)
	if !ok {
		writeError(writer, http.StatusNotFound, "vehicle session not found")
		return
	}
	if _, err := s.deps.VehicleIndex.Clear(current.VehicleID, sessionID, current.RunwayID, current.CycleID, time.Now().UTC()); err != nil {
		writeError(writer, http.StatusConflict, err.Error())
		return
	}
	presence, err := s.deps.Vehicles.Clear(sessionID, current.RunwayID, current.CycleID, time.Now().UTC())
	writeResult(writer, presence, err, http.StatusOK)
}

func (s *Server) heartbeatVehicle(writer http.ResponseWriter, request *http.Request) {
	presence, err := s.deps.Vehicles.Heartbeat(chi.URLParam(request, "sessionID"), time.Now().UTC())
	writeResult(writer, presence, err, http.StatusOK)
}

func (s *Server) catalog(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query().Get("q")
	end := request.URL.Query().Get("end")
	runwayID := request.URL.Query().Get("runway_id")
	item, found := s.deps.Catalog.Runway(runwayID)
	endItem, endFound := s.deps.Catalog.RunwayForEnd(end)
	writeJSON(writer, http.StatusOK, map[string]any{
		"items":        s.deps.Catalog.Search(query),
		"runway":       item,
		"runway_found": found,
		"end_runway":   endItem,
		"end_found":    endFound,
	})
}

func (s *Server) interlockState(writer http.ResponseWriter, request *http.Request) {
	runwayID := model.NormalizeRunwayID(chi.URLParam(request, "runwayID"))
	writeJSON(writer, http.StatusOK, map[string]any{
		"decision":         s.deps.Interlock.Decision(runwayID),
		"arbiter_decision": s.deps.Arbiter.Decision(runwayID),
		"facts":            s.deps.Arbiter.Facts(runwayID),
	})
}

func (s *Server) submitInterlock(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		Source   string `json:"source"`
		Key      string `json:"key"`
		Safe     bool   `json:"safe"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	decision, err := s.deps.Interlock.Submit(input.RunwayID, input.Source, input.Key, input.Safe)
	writeResult(writer, decision, err, http.StatusOK)
}

func (s *Server) listEmergencies(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"items": s.deps.Emergency.Active(request.URL.Query().Get("runway_id"))})
}

func (s *Server) createEmergency(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	isolation, err := s.deps.Emergency.Isolate(input.RunwayID, input.Reason)
	writeResult(writer, isolation, err, http.StatusCreated)
}

func (s *Server) confirmEmergency(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Source string `json:"source"`
		Stable bool   `json:"stable"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	id := chi.URLParam(request, "isolationID")
	complete, err := s.deps.Stability.Confirm(id, input.Source, input.Stable)
	writeResult(writer, map[string]any{"complete": complete, "confirmed": s.deps.Stability.Complete(id), "missing": s.deps.Stability.Missing(id)}, err, http.StatusOK)
}

func (s *Server) clearEmergency(writer http.ResponseWriter, request *http.Request) {
	id := chi.URLParam(request, "isolationID")
	if !s.deps.Stability.Complete(id) {
		writeError(writer, http.StatusConflict, "emergency stability is incomplete")
		return
	}
	isolation, err := s.deps.Emergency.Clear(id)
	writeResult(writer, isolation, err, http.StatusOK)
}

func (s *Server) getWindow(writer http.ResponseWriter, request *http.Request) {
	runwayID := chi.URLParam(request, "runwayID")
	window, ok := s.deps.Windows.Current(runwayID)
	writeJSON(writer, http.StatusOK, map[string]any{"window": window, "active": ok, "remaining": s.deps.Windows.Remaining(runwayID).String()})
}

func (s *Server) openWindow(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		Minutes  int    `json:"minutes"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	window, err := s.deps.Windows.Open(input.RunwayID, time.Duration(input.Minutes)*time.Minute)
	writeResult(writer, window, err, http.StatusCreated)
}

func (s *Server) closeWindow(writer http.ResponseWriter, request *http.Request) {
	err := s.deps.Windows.Close(chi.URLParam(request, "runwayID"))
	writeResult(writer, map[string]bool{"closed": err == nil}, err, http.StatusOK)
}

func (s *Server) assignHandover(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		CycleID  string `json:"cycle_id"`
		OwnerID  string `json:"owner_id"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	lease, err := s.deps.Handover.Assign(input.RunwayID, input.CycleID, input.OwnerID)
	writeResult(writer, lease, err, http.StatusOK)
}

func (s *Server) authorizeHandover(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		CycleID  string `json:"cycle_id"`
		OwnerID  string `json:"owner_id"`
		Epoch    uint64 `json:"epoch"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	err := s.deps.Handover.Authorize(input.RunwayID, input.CycleID, input.OwnerID, input.Epoch)
	writeResult(writer, map[string]bool{"authorized": err == nil}, err, http.StatusOK)
}

func (s *Server) raiseAlert(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		Severity string `json:"severity"`
		Source   string `json:"source"`
		Message  string `json:"message"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	writeJSON(writer, http.StatusCreated, s.deps.Alerts.Raise(input.RunwayID, input.Severity, input.Source, input.Message))
}

func (s *Server) clearAlert(writer http.ResponseWriter, request *http.Request) {
	item, ok := s.deps.Alerts.Clear(chi.URLParam(request, "alertID"))
	if !ok {
		writeError(writer, http.StatusNotFound, "alert not found")
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (s *Server) lightingBudget(writer http.ResponseWriter, request *http.Request) {
	runwayID := model.NormalizeRunwayID(chi.URLParam(request, "runwayID"))
	used, capacity := s.deps.Budget.Usage(runwayID)
	writeJSON(writer, http.StatusOK, map[string]any{"used": used, "capacity": capacity, "reservations": s.deps.Budget.Reservations(runwayID)})
}

func (s *Server) lightingReadings(writer http.ResponseWriter, request *http.Request) {
	runwayID := request.URL.Query().Get("runway_id")
	end := request.URL.Query().Get("end")
	reading, found := s.deps.Controller.Reading(runwayID, end)
	scene, sceneFound := s.deps.Lighting.Get(runwayID, end)
	writeJSON(writer, http.StatusOK, map[string]any{
		"items":         s.deps.Controller.Readings(),
		"reading":       reading,
		"reading_found": found,
		"scene":         scene,
		"scene_found":   sceneFound,
		"aligned":       s.deps.Controller.TargetAligned(runwayID, end),
	})
}

func (s *Server) applyLightingReading(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID   string `json:"runway_id"`
		End        string `json:"end"`
		Circuit    string `json:"circuit"`
		Brightness int    `json:"brightness"`
		CurrentMA  int    `json:"current_ma"`
		Healthy    bool   `json:"healthy"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	packet, err := s.deps.Controller.EncodeTarget(input.RunwayID, input.End, input.Circuit, input.Brightness, input.CurrentMA, input.Healthy)
	if err != nil {
		writeError(writer, http.StatusConflict, err.Error())
		return
	}
	reading, err := s.deps.Controller.ApplyPacket(packet)
	writeResult(writer, reading, err, http.StatusOK)
}

func (s *Server) listClearances(writer http.ResponseWriter, request *http.Request) {
	runwayID := request.URL.Query().Get("runway_id")
	writeJSON(writer, http.StatusOK, map[string]any{
		"items":          s.deps.Clearance.Active(runwayID),
		"blocked_reason": s.deps.Clearance.BlockedReason(runwayID),
	})
}

func (s *Server) getClearance(writer http.ResponseWriter, request *http.Request) {
	permit, ok := s.deps.Permits.Get(chi.URLParam(request, "permitID"))
	if !ok {
		writeError(writer, http.StatusNotFound, "permit not found")
		return
	}
	writeJSON(writer, http.StatusOK, permit)
}

func (s *Server) issueReopenPermit(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		CycleID  string `json:"cycle_id"`
		Minutes  int    `json:"minutes"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	permit, err := s.deps.ReopenPermit.Issue(input.RunwayID, input.CycleID, time.Duration(input.Minutes)*time.Minute)
	writeResult(writer, permit, err, http.StatusCreated)
}

func (s *Server) incidentAttempt(writer http.ResponseWriter, request *http.Request) {
	id := chi.URLParam(request, "incidentID")
	attempt, found := s.deps.Clearer.Attempt(id)
	writeJSON(writer, http.StatusOK, map[string]any{"attempt": attempt, "found": found, "gate_open_count": s.deps.Clearer.GateOpenCount(id)})
}

func (s *Server) occupancy(writer http.ResponseWriter, request *http.Request) {
	runwayID := chi.URLParam(request, "runwayID")
	cycleID := chi.URLParam(request, "cycleID")
	writeJSON(writer, http.StatusOK, map[string]any{"present": s.deps.Occupancy.Present(runwayID, cycleID), "all_clear": s.deps.Occupancy.AllClear(runwayID, cycleID)})
}
