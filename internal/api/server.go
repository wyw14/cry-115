package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"runwayguard/internal/alert"
	"runwayguard/internal/clearance"
	"runwayguard/internal/closure"
	"runwayguard/internal/emergency"
	"runwayguard/internal/incursion"
	"runwayguard/internal/inspection"
	"runwayguard/internal/interlock"
	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
	"runwayguard/internal/monitor"
	"runwayguard/internal/runway"
	"runwayguard/internal/vehicle"
	"runwayguard/internal/weather"
)

type Dependencies struct {
	Runways      *runway.Availability
	Catalog      *runway.Catalog
	Circuits     *runway.Circuit
	Closures     *closure.Coordinator
	Reopen       *closure.Reopen
	Occupancy    *closure.Occupancy
	Handover     *closure.Handover
	Lighting     *lighting.Scenes
	Budget       *lighting.Budget
	Controller   *lighting.Controller
	Faults       *lighting.FaultHandler
	Inspections  *inspection.Service
	Incursions   *incursion.Service
	Clearer      *incursion.Clearer
	Clearance    *clearance.Service
	Permits      *clearance.Permits
	Windows      *clearance.Windows
	ReopenPermit *clearance.ReopenAuthority
	Vehicles     *vehicle.Registry
	VehicleIndex *vehicle.SessionIndex
	Heartbeats   *vehicle.Heartbeats
	Weather      *weather.Windows
	WeatherState *weather.Service
	Interlock    *interlock.Service
	Arbiter      *interlock.Arbiter
	Emergency    *emergency.Coordinator
	Stability    *emergency.Stability
	Alerts       *alert.Stream
	Monitor      *monitor.Monitor
	Health       *monitor.Health
	Events       *monitor.EventFeed
	WebRoot      string
}

type Server struct {
	deps   Dependencies
	router chi.Router
}

func NewServer(deps Dependencies) (*Server, error) {
	if deps.Runways == nil || deps.Catalog == nil || deps.Closures == nil || deps.Lighting == nil || deps.Inspections == nil || deps.Incursions == nil || deps.Clearance == nil || deps.Health == nil {
		return nil, fmt.Errorf("api dependencies are incomplete")
	}
	server := &Server{deps: deps, router: chi.NewRouter()}
	server.routes()
	return server, nil
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) routes() {
	s.router.Use(s.requestID)
	s.router.Get("/healthz", s.health)
	s.router.Route("/api", func(router chi.Router) {
		router.Get("/runways", s.listRunways)
		router.Get("/lighting", s.listLighting)
		router.Get("/inspections", s.listInspections)
		router.Get("/incidents", s.listIncidents)
		router.Get("/closures", s.listClosures)
		router.Get("/alerts", s.listAlerts)
		router.Get("/events", s.listEvents)
		router.Get("/weather", s.listWeather)
		router.Post("/weather", s.observeWeather)
		router.Get("/vehicles", s.listVehicles)
		router.Post("/vehicles", s.enterVehicle)
		router.Post("/vehicles/{sessionID}/clear", s.clearVehicle)
		router.Post("/vehicles/{sessionID}/heartbeat", s.heartbeatVehicle)
		router.Get("/catalog", s.catalog)
		router.Get("/interlocks/{runwayID}", s.interlockState)
		router.Post("/interlocks", s.submitInterlock)
		router.Get("/emergencies", s.listEmergencies)
		router.Post("/emergencies", s.createEmergency)
		router.Post("/emergencies/{isolationID}/confirm", s.confirmEmergency)
		router.Post("/emergencies/{isolationID}/clear", s.clearEmergency)
		router.Get("/windows/{runwayID}", s.getWindow)
		router.Post("/windows", s.openWindow)
		router.Post("/windows/{runwayID}/close", s.closeWindow)
		router.Post("/handovers", s.assignHandover)
		router.Post("/handovers/authorize", s.authorizeHandover)
		router.Post("/alerts", s.raiseAlert)
		router.Post("/alerts/{alertID}/clear", s.clearAlert)
		router.Get("/lighting/budget/{runwayID}", s.lightingBudget)
		router.Get("/lighting/readings", s.lightingReadings)
		router.Post("/lighting/readings", s.applyLightingReading)
		router.Get("/clearances", s.listClearances)
		router.Get("/clearances/{permitID}", s.getClearance)
		router.Post("/reopen-permits", s.issueReopenPermit)
		router.Get("/state", s.state)
		router.Post("/closures", s.createClosure)
		router.Post("/closures/{cycleID}/closed", s.confirmClosed)
		router.Post("/closures/{cycleID}/reopen", s.reopen)
		router.Post("/closures/{cycleID}/finish", s.finishReopen)
		router.Post("/lighting/scenes", s.createScene)
		router.Post("/lighting/scenes/{commandID}/ack", s.ackScene)
		router.Post("/lighting/faults", s.reportFault)
		router.Post("/inspections", s.createInspection)
		router.Post("/inspections/{sessionID}/evidence", s.recordInspection)
		router.Post("/incidents", s.createIncident)
		router.Post("/incidents/{incidentID}/clear", s.clearIncident)
		router.Get("/incidents/{incidentID}/attempt", s.incidentAttempt)
		router.Get("/occupancy/{runwayID}/{cycleID}", s.occupancy)
		router.Post("/clearances", s.createClearance)
	})
	s.router.Get("/", func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "/web/closures.html", http.StatusTemporaryRedirect)
	})
	s.router.Handle("/web/*", http.StripPrefix("/web/", http.FileServer(http.Dir(s.deps.WebRoot))))
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := strings.TrimSpace(request.Header.Get("X-Request-ID"))
		if requestID == "" {
			requestID = uuid.NewString()
		}
		writer.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(writer, request)
	})
}

func (s *Server) health(writer http.ResponseWriter, request *http.Request) {
	status := http.StatusOK
	if !s.deps.Health.Ready() {
		status = http.StatusServiceUnavailable
	}
	writeJSON(writer, status, s.deps.Health.Snapshot())
}

func (s *Server) listRunways(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"items": s.deps.Runways.List()})
}

func (s *Server) listLighting(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"scenes": s.deps.Lighting.List(), "faults": s.deps.Faults.List()})
}

func (s *Server) listInspections(writer http.ResponseWriter, request *http.Request) {
	items := s.deps.Inspections.List()
	result := make([]map[string]any, 0, len(items))
	for _, session := range items {
		validation := "valid"
		for _, evidence := range session.Evidence {
			if err := inspection.ValidateEvidence(evidence, time.Now().UTC(), 24*time.Hour); err != nil {
				validation = err.Error()
				break
			}
		}
		result = append(result, map[string]any{
			"session":      session,
			"coverage":     inspection.EvaluateCoverage(session),
			"evidence_ids": inspection.EvidenceIDs(session),
			"validation":   validation,
		})
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": items, "reviews": result})
}

func (s *Server) listIncidents(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"items": s.deps.Incursions.List()})
}

func (s *Server) listClosures(writer http.ResponseWriter, request *http.Request) {
	filter, err := ParseClosureFilter(request.URL.Query())
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	items := s.deps.Closures.List()
	filtered := items[:0]
	for _, item := range items {
		if filter.RunwayID != "" && item.RunwayID != model.NormalizeRunwayID(filter.RunwayID) {
			continue
		}
		if filter.State != "" && string(item.State) != filter.State {
			continue
		}
		if filter.OwnerID != "" && item.OwnerID != filter.OwnerID {
			continue
		}
		filtered = append(filtered, item)
	}
	offset, limit := PageBounds(request.URL.Query(), 50, 200)
	if offset > len(filtered) {
		offset = len(filtered)
	}
	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": filtered[offset:end], "total": len(filtered)})
}

func (s *Server) listAlerts(writer http.ResponseWriter, request *http.Request) {
	activeOnly := request.URL.Query().Get("active") == "true"
	writeJSON(writer, http.StatusOK, map[string]any{"items": s.deps.Monitor.AlertList(activeOnly), "source_items": s.deps.Alerts.List(activeOnly)})
}

func (s *Server) state(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.deps.Monitor.Snapshot())
}

func (s *Server) createClosure(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		Reason   string `json:"reason"`
		OwnerID  string `json:"owner_id"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	cycle, err := s.deps.Closures.Request(input.RunwayID, input.Reason, input.OwnerID)
	writeResult(writer, cycle, err, http.StatusCreated)
}

func (s *Server) confirmClosed(writer http.ResponseWriter, request *http.Request) {
	cycle, err := s.deps.Closures.ConfirmClosed(chi.URLParam(request, "cycleID"))
	writeResult(writer, cycle, err, http.StatusOK)
}

func (s *Server) reopen(writer http.ResponseWriter, request *http.Request) {
	cycleID := chi.URLParam(request, "cycleID")
	cycle, ok := s.deps.Closures.Get(cycleID)
	if !ok {
		writeError(writer, http.StatusNotFound, "closure cycle not found")
		return
	}
	updated, err := s.deps.Reopen.Begin(cycle.RunwayID, cycle.ID)
	writeResult(writer, updated, err, http.StatusOK)
}

func (s *Server) finishReopen(writer http.ResponseWriter, request *http.Request) {
	cycle, err := s.deps.Reopen.Finish(chi.URLParam(request, "cycleID"))
	writeResult(writer, cycle, err, http.StatusOK)
}

func (s *Server) createScene(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID   string `json:"runway_id"`
		End        string `json:"end"`
		Name       string `json:"name"`
		Brightness int    `json:"brightness"`
		Amps       int    `json:"amps"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	scene, err := s.deps.Lighting.Request(input.RunwayID, input.End, input.Name, input.Brightness, input.Amps)
	writeResult(writer, scene, err, http.StatusCreated)
}

func (s *Server) ackScene(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		End      string `json:"end"`
		Revision uint64 `json:"revision"`
		Epoch    uint64 `json:"epoch"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	scene, err := s.deps.Lighting.Acknowledge(input.RunwayID, input.End, chi.URLParam(request, "commandID"), input.Revision, input.Epoch)
	writeResult(writer, scene, err, http.StatusOK)
}

func (s *Server) reportFault(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		Circuit  string `json:"circuit"`
		Healthy  bool   `json:"healthy"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	health, err := s.deps.Faults.Report(input.RunwayID, input.Circuit, input.Healthy, input.Reason)
	writeResult(writer, health, err, http.StatusOK)
}

func (s *Server) createInspection(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string   `json:"runway_id"`
		CycleID  string   `json:"cycle_id"`
		Zones    []string `json:"zones"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	session, err := s.deps.Inspections.Start(input.RunwayID, input.CycleID, input.Zones)
	writeResult(writer, session, err, http.StatusCreated)
}

func (s *Server) recordInspection(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Zone      string `json:"zone"`
		Result    string `json:"result"`
		Inspector string `json:"inspector"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	session, err := s.deps.Inspections.Record(chi.URLParam(request, "sessionID"), input.Zone, input.Result, input.Inspector)
	writeResult(writer, session, err, http.StatusOK)
}

func (s *Server) createIncident(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		SensorID string `json:"sensor_id"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	incident, err := s.deps.Incursions.Detect(input.RunwayID, input.SensorID)
	writeResult(writer, incident, err, http.StatusCreated)
}

func (s *Server) clearIncident(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		GateID string `json:"gate_id"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	incident, err := s.deps.Incursions.Clear(chi.URLParam(request, "incidentID"), input.GateID)
	writeResult(writer, incident, err, http.StatusOK)
}

func (s *Server) createClearance(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RunwayID string `json:"runway_id"`
		Kind     string `json:"kind"`
		Minutes  int    `json:"minutes"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	permit, err := s.deps.Clearance.Request(input.RunwayID, input.Kind, time.Duration(input.Minutes)*time.Minute)
	writeResult(writer, permit, err, http.StatusCreated)
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, target any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, 1024*1024)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid request body: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(writer, http.StatusBadRequest, "request body must contain one JSON value")
		return false
	}
	return true
}

func writeResult(writer http.ResponseWriter, value any, err error, success int) {
	if err != nil {
		writeError(writer, http.StatusConflict, err.Error())
		return
	}
	writeJSON(writer, success, value)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]any{"error": message})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func ResolveWebRoot(configured string) (string, error) {
	if configured == "" {
		configured = "web"
	}
	absolute, err := filepath.Abs(configured)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absolute)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("web root is not available: %s", absolute)
	}
	return absolute, nil
}
