package app

import (
	"fmt"
	"net/http"
	"time"

	"runwayguard/internal/alert"
	"runwayguard/internal/api"
	"runwayguard/internal/clearance"
	"runwayguard/internal/closure"
	"runwayguard/internal/emergency"
	"runwayguard/internal/incursion"
	"runwayguard/internal/inspection"
	"runwayguard/internal/interlock"
	"runwayguard/internal/journal"
	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
	"runwayguard/internal/monitor"
	"runwayguard/internal/runway"
	"runwayguard/internal/vehicle"
	"runwayguard/internal/weather"
)

type Config struct {
	DataRoot string
	WebRoot  string
}

type Application struct {
	Handler      http.Handler
	Journal      *journal.Store
	Snapshots    *journal.SnapshotStore
	Cursors      *journal.CursorStore
	Runways      *runway.Availability
	Catalog      *runway.Catalog
	Circuits     *runway.Circuit
	Budget       *lighting.Budget
	Vehicles     *vehicle.Registry
	VehicleIndex *vehicle.SessionIndex
	Heartbeats   *vehicle.Heartbeats
	Scenes       *lighting.Scenes
	Controller   *lighting.Controller
	Faults       *lighting.FaultHandler
	Weather      *weather.Windows
	WeatherState *weather.Service
	Permits      *clearance.Permits
	Evaluator    *clearance.Evaluator
	Clearance    *clearance.Service
	Windows      *clearance.Windows
	Inspections  *inspection.Service
	Snapshotter  *inspection.Snapshotter
	Closures     *closure.Coordinator
	Reopen       *closure.Reopen
	ReopenPermit *clearance.ReopenAuthority
	Occupancy    *closure.Occupancy
	Handover     *closure.Handover
	Gate         *closure.Gate
	Incursions   *incursion.Service
	Receiver     *incursion.Receiver
	Clearer      *incursion.Clearer
	Alerts       *alert.Stream
	Retries      *alert.Retry
	Arbiter      *interlock.Arbiter
	Interlock    *interlock.Service
	Emergency    *emergency.Coordinator
	Stability    *emergency.Stability
	Monitor      *monitor.Monitor
	Events       *monitor.EventFeed
	Health       *monitor.Health
}

func New(config Config) (*Application, error) {
	if config.DataRoot == "" {
		return nil, fmt.Errorf("data root is required")
	}
	webRoot, err := api.ResolveWebRoot(config.WebRoot)
	if err != nil {
		return nil, err
	}
	journalStore, err := journal.NewStore(config.DataRoot)
	if err != nil {
		return nil, err
	}
	snapshotStore, err := journal.NewSnapshotStore(config.DataRoot)
	if err != nil {
		return nil, err
	}
	cursorStore, err := journal.NewCursorStore(config.DataRoot)
	if err != nil {
		return nil, err
	}
	initial := []model.Runway{
		{ID: "18", Name: "Runway 18/36", Ends: []string{"18", "36"}, State: model.RunwayOpen},
		{ID: "05", Name: "Runway 05/23", Ends: []string{"05", "23"}, State: model.RunwayOpen},
	}
	catalog, err := runway.NewCatalog(initial)
	if err != nil {
		return nil, err
	}
	runwayAvailability := runway.NewAvailability(journalStore, initial)
	circuits := runway.NewCircuit(map[string]int{"18": 100, "05": 90})
	budget := lighting.NewBudget(circuits)
	scenes := lighting.NewScenes(budget, journalStore)
	controller := lighting.NewController(scenes)
	faults := lighting.NewFaultHandler(journalStore, []string{"approach", "threshold", "entry"})
	vehicles := vehicle.NewRegistry(journalStore)
	vehicleIndex := vehicle.NewSessionIndex()
	heartbeats := vehicle.NewHeartbeats(30 * time.Second)
	occupancy := closure.NewOccupancy()
	vehicles.Subscribe(func(presence model.VehiclePresence) {
		_ = vehicleIndex.Apply(presence)
		occupancy.Watch(presence)
		heartbeats.Observe(presence.SessionID, presence.SeenAt)
	})
	weatherWindows := weather.NewWindows(journalStore)
	weatherWindows.SetClock(time.Now)
	weatherState := weather.NewService(weatherWindows, runwayAvailability, 20)
	weatherState.SetThreshold(20)
	permits := clearance.NewPermits(journalStore)
	evaluator := clearance.NewEvaluator(runwayAvailability, weatherWindows, 20)
	runwayAvailability.Subscribe(func(item model.Runway) { evaluator.Invalidate(item.ID) })
	clearanceService := clearance.NewService(evaluator, permits, faults)
	windows := clearance.NewWindows(snapshotStore)
	windows.SetClock(time.Now)
	if err := windows.Restore(); err != nil {
		return nil, err
	}
	sessions := inspection.NewSessions(journalStore)
	snapshotter := inspection.NewSnapshotter(snapshotStore)
	inspectionService := inspection.NewService(sessions, snapshotter)
	if err := inspectionService.Restore(); err != nil {
		return nil, err
	}
	reopenAuthority := clearance.NewReopenAuthority(snapshotter, permits)
	closures := closure.NewCoordinator(runwayAvailability, journalStore)
	reopen := closure.NewReopen(closures, vehicles, inspectionService, scenes)
	handover := closure.NewHandover(snapshotStore)
	gate := closure.NewGate()
	receiver := incursion.NewReceiver(journalStore)
	retries := alert.NewRetry()
	clearer := incursion.NewClearer(receiver, gate, retries)
	incursionService := incursion.NewService(receiver, clearer, runwayAvailability)
	if err := incursionService.Validate(); err != nil {
		return nil, err
	}
	arbiter := interlock.NewArbiter()
	interlockService := interlock.NewService(arbiter, clearanceService, faults)
	emergencyCoordinator := emergency.NewCoordinator(runwayAvailability, interlockService, scenes)
	stability := emergency.NewStability([]string{"lighting", "gates", "sensors"})
	alerts := alert.NewStream()
	stateMonitor := monitor.New()
	stateMonitor.Bind(runwayAvailability, closures, scenes, arbiter, alerts)
	eventFeed := monitor.NewEventFeed(500)
	journalStore.Subscribe(eventFeed.Add)
	health := monitor.NewHealth()
	health.Set("journal", true, "event store ready")
	health.Set("snapshots", true, "snapshot store ready")
	health.Set("interlock", true, "arbiter ready")
	health.Set("lighting", true, "controller ready")
	health.Set("runway-states", len(model.AllRunwayStates()) > 0, fmt.Sprintf("closed-state-check=%t", model.IsClosedState(model.RunwayClosed)))
	permits.Subscribe(func(permit model.Permit) {
		health.Set("clearance", true, "last permit "+permit.ID)
	})
	for _, item := range runwayAvailability.List() {
		stateMonitor.Runway(item)
	}
	application := &Application{
		Journal:      journalStore,
		Snapshots:    snapshotStore,
		Cursors:      cursorStore,
		Runways:      runwayAvailability,
		Catalog:      catalog,
		Circuits:     circuits,
		Budget:       budget,
		Vehicles:     vehicles,
		VehicleIndex: vehicleIndex,
		Heartbeats:   heartbeats,
		Scenes:       scenes,
		Controller:   controller,
		Faults:       faults,
		Weather:      weatherWindows,
		WeatherState: weatherState,
		Permits:      permits,
		Evaluator:    evaluator,
		Clearance:    clearanceService,
		Windows:      windows,
		Inspections:  inspectionService,
		Snapshotter:  snapshotter,
		Closures:     closures,
		Reopen:       reopen,
		ReopenPermit: reopenAuthority,
		Occupancy:    occupancy,
		Handover:     handover,
		Gate:         gate,
		Incursions:   incursionService,
		Receiver:     receiver,
		Clearer:      clearer,
		Alerts:       alerts,
		Retries:      retries,
		Arbiter:      arbiter,
		Interlock:    interlockService,
		Emergency:    emergencyCoordinator,
		Stability:    stability,
		Monitor:      stateMonitor,
		Events:       eventFeed,
		Health:       health,
	}
	if _, err := application.RecoverAll(); err != nil {
		return nil, err
	}
	for _, runwayID := range catalog.IDs() {
		if _, ok := weatherWindows.Current(runwayID); ok {
			continue
		}
		if _, err := weatherWindows.Observe(runwayID, 4, 30*time.Minute); err != nil {
			return nil, err
		}
	}
	server, err := api.NewServer(api.Dependencies{
		Runways:      runwayAvailability,
		Catalog:      catalog,
		Circuits:     circuits,
		Closures:     closures,
		Reopen:       reopen,
		Occupancy:    occupancy,
		Handover:     handover,
		Lighting:     scenes,
		Budget:       budget,
		Controller:   controller,
		Faults:       faults,
		Inspections:  inspectionService,
		Incursions:   incursionService,
		Clearer:      clearer,
		Clearance:    clearanceService,
		Permits:      permits,
		Windows:      windows,
		ReopenPermit: reopenAuthority,
		Vehicles:     vehicles,
		VehicleIndex: vehicleIndex,
		Heartbeats:   heartbeats,
		Weather:      weatherWindows,
		WeatherState: weatherState,
		Interlock:    interlockService,
		Arbiter:      arbiter,
		Emergency:    emergencyCoordinator,
		Stability:    stability,
		Alerts:       alerts,
		Monitor:      stateMonitor,
		Health:       health,
		Events:       eventFeed,
		WebRoot:      webRoot,
	})
	if err != nil {
		return nil, err
	}
	application.Handler = server.Handler()
	return application, nil
}
