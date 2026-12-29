// Package mockgame is a stand-in for the game that streams made-up telemetry.
package mockgame

import (
	"context"
	"crypto/subtle"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/timfallmk/versebridge/internal/scpb"
)

// Game serves telemetry. Frame builds the nth frame of a stream; a nil result
// ends the stream.
type Game struct {
	scpb.UnimplementedGameTelemetryServiceServer
	Passphrase string
	Interval   time.Duration
	Frame      func(n int) *scpb.TelemetryStreamResponse
}

// Serve blocks until ctx ends.
func (g *Game) Serve(ctx context.Context, l net.Listener) error {
	s := grpc.NewServer()
	scpb.RegisterGameTelemetryServiceServer(s, g)
	stop := context.AfterFunc(ctx, s.Stop)
	defer stop()
	return s.Serve(l)
}

// TelemetryStream implements the game's streaming call.
func (g *Game) TelemetryStream(_ *scpb.TelemetryStreamRequest, s grpc.ServerStreamingServer[scpb.TelemetryStreamResponse]) error {
	md, _ := metadata.FromIncomingContext(s.Context())
	got := md.Get("authorization")
	if len(got) != 1 || subtle.ConstantTimeCompare([]byte(got[0]), []byte("Bearer "+g.Passphrase)) != 1 {
		return status.Error(codes.Unauthenticated, "missing or wrong passphrase")
	}
	t := time.NewTicker(g.Interval)
	defer t.Stop()
	for n := 0; ; n++ {
		f := g.Frame(n)
		if f == nil {
			return nil
		}
		if err := s.Send(f); err != nil {
			return err
		}
		select {
		case <-s.Context().Done():
			return s.Context().Err()
		case <-t.C:
		}
	}
}

// Flight is a short made-up quantum trip that repeats.
func Flight(n int) *scpb.TelemetryStreamResponse {
	phase := float32(n%600) / 600
	loc := func(id, name string) *scpb.LocationName { return &scpb.LocationName{Id: id, DisplayName: name} }
	g := func(cur, max float32) *scpb.Gauge { return &scpb.Gauge{Current: cur, Max: max} }
	f := &scpb.TelemetryStreamResponse{
		Header: &scpb.FrameHeader{Sequence: uint64(n + 1), GameTimeUnixMs: time.Now().UnixMilli()},
		Game:   &scpb.GameFrame{State: scpb.GameState_GAME_STATE_IN_GAME, GameMode: "SC_Default"},
		Vehicle: &scpb.VehicleFrame{State: &scpb.VehicleState{
			Name: "Drake Cutlass Black", ClassName: "DRAK_Cutlass_Black", Manufacturer: "Drake Interplanetary",
			Type: scpb.VehicleType_VEHICLE_TYPE_SPACESHIP, Health: proto.Float32(0.97),
			Shields: &scpb.VehicleShields{Level: 0.8, Faces: []float32{0.8}},
			Power:   &scpb.VehiclePowerState{Powerplants: true, Engines: true, Coolers: true},
			Flight: &scpb.VehicleFlight{
				State: &scpb.VehicleFlightState{Gear: scpb.VehicleComponentDeploymentState_VEHICLE_COMPONENT_DEPLOYMENT_STATE_RETRACTED.Enum()},
				Instruments: &scpb.VehicleFlightInstruments{Speed: 200 + 50*phase, HydrogenFuel: 1 - phase/2,
					QuantumFuel: proto.Float32(0.75), RadarAltitude: 3.4028235e38, Heading: 360 * phase},
			},
			QuantumTravel: &scpb.VehicleQuantumTravel{State: scpb.QuantumTravelState_QUANTUM_TRAVEL_STATE_TRAVELING,
				Destination: loc("ArcCorp", "ArcCorp"), EtaSeconds: proto.Float32(120 * (1 - phase))},
		}},
		Weapons: &scpb.WeaponsFrame{PresetName: "All Weapons",
			Weapons:         []*scpb.WeaponState{{Name: "Mantis GT-220 Gatling", IsPowered: true, ReadyToFire: true, ContainedInPreset: true}},
			Countermeasures: []*scpb.Countermeasures{{Type: scpb.Countermeasures_COUNTERMEASURE_TYPE_DECOY, Amount: 24}}},
		Actor: &scpb.ActorFrame{
			Vitals: &scpb.ActorVitals{Health: g(100, 100), Hunger: g(80, 100), Thirst: g(65, 100), HeartRate: 72, Pressure: 1},
			State: &scpb.ActorState{Locomotion: scpb.ActorLocomotionState_ACTOR_LOCOMOTION_STATE_SEATED,
				CrewRole: scpb.ActorCrewRole_ACTOR_CREW_ROLE_PILOT, SeatName: "Pilot Seat", UecBalance: 1234567, PlayerName: "MockCitizen",
				Location: &scpb.ActorLocation{Hierarchy: []*scpb.LocationName{loc("Stanton", "Stanton"), loc("Crusader", "Crusader")},
					Jurisdiction: loc("Crusader", "Crusader Industries")},
				TrackedContract: &scpb.ActorContract{Revision: 7}},
			Environment: &scpb.ActorEnvironment{ExternalTemperature: 21, BreathableAtmosphere: true},
		},
	}
	if n == 0 {
		f.Actor.State.TrackedContract.Details = &scpb.ContractDetails{Title: "Mock Delivery", GiverName: "Covalex",
			CurrentObjective: &scpb.ContractObjective{Text: "Deliver 0/3 boxes to Area18"}, ObjectivesTotal: 1}
		f.Events = &scpb.EventsFrame{Events: []*scpb.GameEvent{{Type: scpb.GameEvent_GAME_EVENT_TYPE_ACTOR_ENTER_SEAT}}}
	}
	return f
}
