package lua

import (
	rt "github.com/internetisalie/golua/runtime"
)

// The screeps module and the methods of its objects. Each capability has a file, <name>_api.go, that
// holds its methods and registers them; this one puts them together.

// initAPI builds the built-in require("screeps") module table and reusable metatables.
// No Screeps globals are placed in _G.
func (vm *BotVM) initAPI() {
	vm.initMetatables()
	vm.screepsMod = vm.buildScreepsModule()
	vm.initRawMemory()
	if pkg, ok := vm.R.GlobalEnv().Get(rt.StringValue("package")).TryTable(); ok {
		if loaded, ok := pkg.Get(rt.StringValue("loaded")).TryTable(); ok {
			loaded.Set(rt.StringValue("screeps"), rt.TableValue(vm.screepsMod))
		}
	}
}

func (vm *BotVM) buildScreepsModule() *rt.Table {
	mod := rt.NewTable()

	setConstants(mod)
	tblSet(mod, "Room", rt.TableValue(vm.buildRoomModule()))
	tblSet(mod, "RoomPosition", rt.FunctionValue(vm.newGoFunc("screeps.RoomPosition", vm.posNew, 3, false)))
	tblSet(mod, "PathFinder", rt.TableValue(vm.buildPathFinder()))
	tblSet(mod, "PowerCreep", rt.TableValue(vm.buildPowerCreepModule()))

	// log(...) console logger
	tblSet(mod, "log", rt.FunctionValue(vm.newGoFunc("screeps.log", vm.luaPrint, 0, true)))

	// Persistent Memory table
	mem := rt.NewTable()
	tblSet(mem, "creeps", rt.TableValue(rt.NewTable()))
	tblSet(mem, "rooms", rt.TableValue(rt.NewTable()))
	tblSet(mod, "Memory", rt.TableValue(mem))

	// Game placeholder (refreshed every tick in refreshGame)
	tblSet(mod, "Game", rt.TableValue(rt.NewTable()))

	return mod
}

func (vm *BotVM) initMetatables() {
	vm.initPositionMT()
	vm.initVisualMT()
	vm.initStoreMT()
	vm.initRoomMT()
	vm.initCreepMT()
	vm.initPowerCreepMT()
	vm.initSpawnMT()
	vm.initStructureMTs()
	vm.initFlagMT()
	vm.initMarketMT()
	vm.initCostMatrixMT()
}
