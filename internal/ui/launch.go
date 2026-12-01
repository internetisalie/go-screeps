package ui

import (
	"context"
	"time"

	"go-screeps/internal/screeps"
)

type (
	launchMode   interface{ start(*viewerState, string) }
	remoteLaunch struct{ serverURL, username, password string }
)

func (r remoteLaunch) start(s *viewerState, room string) {
	client := screeps.NewClient(r.serverURL, r.username, r.password, s.session.onUpdate)
	s.session.provider = remoteRoomProvider{client, s.session.appCtx}
	go client.Start(s.session.appCtx, room)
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
}

func (l localLaunch) start(s *viewerState, room string) { s.localConfig = &l; s.startLocalSim(false) }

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
	botRoster     interface{ botRoster() }
	embeddedBots  struct{ rival string }
	directoryBots string
)

func (embeddedBots) botRoster()  {}
func (directoryBots) botRoster() {}
