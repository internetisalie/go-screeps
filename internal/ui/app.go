package ui

import (
	"context"
	"flag"
	"fmt"
	"image"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"

	"go-screeps/internal/desktop"
	"go-screeps/internal/presets"
)

var (
	mainWinMu sync.RWMutex
	mainWin   *gowaku.WindowHandle
)

func setMainWindow(w *gowaku.WindowHandle) {
	mainWinMu.Lock()
	mainWin = w
	mainWinMu.Unlock()
}

// windowOf is the window ctx is in, or nil outside gowaku.Run, as under gowakutest, where
// gowaku.WindowOf panics.
func windowOf(ctx core.BuildContext) (w *gowaku.WindowHandle) {
	defer func() {
		if recover() != nil {
			w = nil
		}
	}()
	return gowaku.WindowOf(ctx)
}

func activateMainWindow() {
	gowaku.Post(func() {
		mainWinMu.RLock()
		w := mainWin
		mainWinMu.RUnlock()
		if w != nil {
			w.Show()
			w.Activate()
		}
	})
}

// acquireSingleInstance uses a Linux abstract Unix domain socket so the kernel
// automatically cleans it up on exit/crash (no stale lock files). If another
func defaultStatePath() string {
	// Prefer a local world_state.json if one already exists in the working directory.
	if _, err := os.Stat("world_state.json"); err == nil {
		if abs, absErr := filepath.Abs("world_state.json"); absErr == nil {
			return abs
		}
		return "world_state.json"
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "go-screeps", "world_state.json")
	}
	return "world_state.json"
}

func singleInstanceSocket() string {
	if runtime.GOOS == "linux" {
		return fmt.Sprintf("@go-screeps-instance-%d", os.Getuid())
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("go-screeps-%d.sock", os.Getuid()))
}

// acquireSingleInstance enforces a single running instance via a Unix domain socket.
// If another instance is already running, it signals it to activate and returns (nil, false).
func acquireSingleInstance() (net.Listener, bool) {
	socketName := singleInstanceSocket()
	ctx := context.Background()
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "unix", socketName)
	if err == nil {
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				_ = conn.Close()
				activateMainWindow()
			}
		}()
		return ln, true
	}
	// Another instance is running: nudge it to raise/activate its window.
	dialer := net.Dialer{Timeout: 500 * time.Millisecond}
	if conn, dialErr := dialer.DialContext(ctx, "unix", socketName); dialErr == nil {
		_, _ = conn.Write([]byte("ACTIVATE\n"))
		_ = conn.Close()
		return nil, false
	}
	// On non-Linux Unix (e.g. macOS), a crashed process can leave a stale socket file behind.
	if runtime.GOOS != "linux" && !strings.HasPrefix(socketName, "@") {
		_ = os.Remove(socketName)
		if ln2, err2 := lc.Listen(ctx, "unix", socketName); err2 == nil {
			go func() {
				for {
					conn, err := ln2.Accept()
					if err != nil {
						return
					}
					_ = conn.Close()
					activateMainWindow()
				}
			}()
			return ln2, true
		}
	}
	return nil, true
}

// viewerMinSize is the smallest the window goes; every page is tested to fit
// it (TestViewerPagesFitEverySize).
var viewerMinSize = geom.Size{W: 1024, H: 700}

// Run parses the viewer flags and opens the desktop application.
func Run() error {
	server := flag.String("server", "http://localhost:21025", "Screeps server base URL")
	user := flag.String("user", "StarterBot", "Screeps username/email")
	pass := flag.String("pass", "screeps123", "Screeps password")
	room := flag.String("room", "W9N7", "Initial room name")
	local := flag.Bool("local", false, "Run embedded Go engine + Lua bot locally (no Node.js server required)")
	migrate := flag.Bool("migrate", false, "Import full live state (structures, creeps, GameTime) from -db in -local mode")
	dbPath := flag.String("db", "", "Optional path to Screeps db.json to import rooms from in -local mode")
	statePath := flag.String("state", defaultStatePath(), "Path to auto-save/load local world + Lua Memory state (empty disables persistence)")
	botSpec := flag.String("bot", "", "Optional comma-separated Name=Dir@Room bots for -local mode")
	preset := flag.String("preset", defaultPreset, "World a new -local world starts as: "+presetKeys()+" (as the New World dialog's presets)")
	rival := flag.String("rival", "auto", "Rival room for competing embedded raider Lua bot in -local mode ('auto' picks a connected neighbor, '' disables)")
	tick := flag.Duration("tick", 250*time.Millisecond, "Tick period in -local mode")
	timings := flag.Int("tick-timings", 0, "Log elapsed time by tick phase every N completed local ticks (0 disables)")
	seed := flag.Int64("seed", 42, "Room generation seed in -local mode")
	npcKeeper := flag.String("npc-keeper", "", "Run source keepers with a Lua NPC script in -local mode: a directory holding main.lua, or \"lua\" for the bundled port")
	npcInvader := flag.String("npc-invader", "", "Run invaders with a Lua NPC script in -local mode: a directory holding main.lua, or \"lua\" for the bundled port")
	strongholds := flag.Bool("strongholds", true, "Generate invader strongholds in keeper rooms in new -local worlds")
	var worldSize presets.WorldSize
	flag.Var(&worldSize, "world-size", "Size of a new -local world in sectors across and down, WxH (default 1x1), grown north-west from W0N0")
	highways := flag.Bool("highways", true, "Lay out rooms on the 0 and 10 lines of a new -local world as highways, with no controller, sources or mineral")
	multi := flag.Bool("multi", false, "Allow multiple concurrent viewer windows (skip single-instance lock)")
	scene := flag.String("scene", "", "Run a scene locally (it implies -local): a scene_* function of the built-in scenarios (bots/scenarios), or FILE.lua:scene_name")
	profile := flag.Bool("pprof", false, "Serve Go CPU and allocation profiles on 127.0.0.1:6060")
	flag.Parse()
	*local = *local || strings.TrimSpace(*scene) != "" // a scene runs locally
	if err := checkLaunchModeFlags(*local, *botSpec); err != nil {
		return err
	}

	if *migrate && strings.TrimSpace(*dbPath) == "" {
		return fmt.Errorf("-migrate requires an explicit -db path")
	}

	if !*multi {
		if ln, ok := acquireSingleInstance(); !ok {
			log.Printf("go-screeps is already running; activated existing window")
			return nil
		} else if ln != nil {
			defer func() {
				_ = ln.Close()
			}()
		}
	}

	if *profile {
		stop, err := startViewerProfiler()
		if err != nil {
			return err
		}
		defer stop()
	}
	remote := remoteLaunch{serverURL: *server, username: *user, password: *pass}
	var source worldSource = generatedWorld{}
	path := strings.TrimSpace(*dbPath)
	if *migrate {
		source = migratedDatabase(path)
	} else if path != "" {
		source = roomDatabase(path)
	}
	roster, err := launchRoster(*preset, *rival, *botSpec)
	if err != nil {
		return err
	}
	localSim := localLaunch{
		source: source, bots: roster, statePath: *statePath, tickPeriod: *tick, timingWindow: *timings, seed: *seed, npcKeeper: *npcKeeper, npcInvader: *npcInvader, strongholds: *strongholds,
		shape: presets.WorldShape{Size: worldSize, NoHighways: !*highways},
	}
	launch, err := chooseLaunch(*local, *scene, remote, localSim)
	if err != nil {
		return err
	}
	installDesktopFile()
	icons := make([]image.Image, len(desktop.IconSizes))
	for i, size := range desktop.IconSizes {
		icons[i] = desktop.Icon(size)
	}
	app := gowaku.App{
		Title:     desktop.Name,
		AppID:     desktop.AppID,
		Icon:      icons,
		Width:     1280,
		Height:    800,
		MinSize:   viewerMinSize,
		ThemeMode: gowaku.ThemeDark,
		Theme:     viewerTheme(),
		Home:      viewerApp{room: *room, launch: launch, remote: remote, local: localSim},
	}
	defer quitOnSignal(gowaku.Quit)()
	return gowaku.Run(app)
}

// launchPreset is the preset key a new -local world starts as. -rival places the raider of the
// Hivemind vs Raider world, so naming it without -preset starts that world.
// set holds the flags given on the command line (setFlags).
func launchPreset(name string, set map[string]bool) (string, error) {
	if set["rival"] && !set["preset"] {
		return "", nil
	}
	if strings.EqualFold(strings.TrimSpace(name), "duel") {
		return "", nil // the duel as -rival sets it up
	}
	p, ok := presetNamed(name)
	if !ok {
		return "", fmt.Errorf("-preset %q: want one of %s", name, presetKeys())
	}
	if set["rival"] {
		return "", fmt.Errorf("-rival places the duel's raider and cannot be combined with -preset %s", p.key)
	}
	return p.key, nil
}

// launchRoster is the launch's bots: the -bot directories, or the built-in bots in the world
// -preset names.
func launchRoster(preset, rival, botSpec string) (botRoster, error) {
	if spec := strings.TrimSpace(botSpec); spec != "" {
		return directoryBots(spec), nil
	}
	chosen, err := launchPreset(preset, setFlags())
	if err != nil {
		return nil, err
	}
	return embeddedBots{preset: chosen, rival: rival}, nil
}

// setFlags are the names of the flags given on the command line.
func setFlags() map[string]bool {
	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
	return set
}

// chooseLaunch is how the viewer starts: the scene -scene names, the local world, or the server.
func chooseLaunch(local bool, scene string, remote remoteLaunch, localSim localLaunch) (launchMode, error) {
	if name := strings.TrimSpace(scene); name != "" {
		e, err := findScene(name)
		if err != nil {
			return nil, err
		}
		return sceneLaunch{local: localSim, scene: e}, nil
	}
	if local {
		return localSim, nil
	}
	return remote, nil
}

func checkLaunchModeFlags(local bool, botSpec string) error {
	var conflict error
	flag.Visit(func(f *flag.Flag) {
		if conflict != nil {
			return
		}
		switch f.Name {
		case "server", "user", "pass":
			if local {
				conflict = fmt.Errorf("-%s is only valid for a remote session", f.Name)
			}
		case "migrate", "db", "state", "bot", "rival", "preset", "tick", "tick-timings", "seed", "strongholds", "world-size", "highways":
			if !local {
				conflict = fmt.Errorf("-%s requires -local", f.Name)
			}
		}
		if (f.Name == "rival" || f.Name == "preset") && strings.TrimSpace(botSpec) != "" {
			conflict = fmt.Errorf("-%s configures embedded bots and cannot be combined with -bot", f.Name)
		}
	})
	if conflict != nil {
		return conflict
	}
	return nil
}

// installDesktopFile writes the desktop file and icon the desktop matches the window with by its
// app id, before the window opens. A failure costs only the icon, so it is logged, not returned.
func installDesktopFile() {
	p, ok := desktop.PathsFor(os.Environ())
	if !ok {
		return
	}
	exe, err := os.Executable()
	if err == nil {
		err = desktop.Install(p, exe)
	}
	if err != nil {
		log.Printf("desktop file not written; the window shows the default icon: %v", err)
	}
}
