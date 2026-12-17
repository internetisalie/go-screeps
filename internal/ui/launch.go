package ui

import (
	"context"
	"time"

	"go-screeps/internal/presets"
	"go-screeps/internal/screeps"
)

type (
	launchMode   interface{ start(*viewerState, string) }
	remoteLaunch struct{ serverURL, username, password string }
)

func (r remoteLaunch) start(s *viewerState, room string) { s.connectRemote(r, room) }

// openRemote connects to r's server, showing room, in place of any session open.
func (s *viewerSession) openRemote(r remoteLaunch, room string) *screeps.Client {
	s.stopLocal(false)
	s.stopRemote()
	ctx, cancel := context.WithCancel(s.appCtx)
	client := screeps.NewClient(r.serverURL, r.username, r.password, s.onUpdate)
	s.remote, s.remoteCancel = client, cancel
	s.provider = remoteRoomProvider{client, ctx}
	go client.Start(ctx, room)
	return client
}

// stopRemote closes the connection to a server, if any.
func (s *viewerSession) stopRemote() {
	if s.remoteCancel != nil {
		s.remoteCancel()
	}
	if s.remote != nil {
		s.remote, s.remoteCancel, s.provider = nil, nil, nil
	}
}

type remoteRoomProvider struct {
	*screeps.Client
	ctx context.Context
}

func (p remoteRoomProvider) SwitchRoom(room string) { p.Client.SwitchRoom(p.ctx, room) }

type localLaunch struct {
	source       worldSource
	bots         botRoster
	statePath    string
	tickPeriod   time.Duration
	timingWindow int
	seed         int64
	// npcKeeper and npcInvader name Lua scripts for the NPCs: bots.NPCScriptFS.
	npcKeeper, npcInvader string
	strongholds           bool
	// shape is a new world's size and whether it has highway rooms (-world-size, -highways).
	shape presets.WorldShape
}

func (l localLaunch) start(s *viewerState, room string) { s.localConfig = &l; s.startLocalSim(false) }

// sceneLaunch runs a scene (-scene) as the local world, running.
type sceneLaunch struct {
	local localLaunch
	scene sceneEntry
}

func (l sceneLaunch) start(s *viewerState, _ string) {
	s.localConfig = &l.local
	s.runScene(l.scene, false)
}

type (
	worldSource      interface{ worldSource() }
	generatedWorld   struct{}
	roomDatabase     string
	migratedDatabase string
)

func (generatedWorld) worldSource()   {}
func (roomDatabase) worldSource()     {}
func (migratedDatabase) worldSource() {}

type (
	botRoster interface{ botRoster() }
	// embeddedBots are the built-in bots. A new generated world starts as preset (a matchPresets
	// key); with none, it is the starter at home and the raider in rival.
	embeddedBots  struct{ preset, rival string }
	directoryBots string
)

func (embeddedBots) botRoster()  {}
func (directoryBots) botRoster() {}
