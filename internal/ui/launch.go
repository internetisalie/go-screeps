package ui

import (
	"time"

	"go-screeps/internal/screeps"
)

type (
	launchMode   interface{ start(*viewerState, string) }
	remoteLaunch struct{ serverURL, username, password string }
)

func (r remoteLaunch) start(s *viewerState, room string) {
	client := screeps.NewClient(r.serverURL, r.username, r.password, s.session.onUpdate)
	s.session.provider = client
	go client.Start(s.session.appCtx, room)
}

type localLaunch struct {
	source     worldSource
	bots       botRoster
	statePath  string
	tickPeriod time.Duration
	seed       int64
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
