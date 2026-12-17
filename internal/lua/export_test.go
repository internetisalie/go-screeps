package lua

import "go-screeps/internal/engine"

// RefreshGame rebuilds vm's Game table from world, as each turn does before the bot's loop runs.
func (vm *BotVM) RefreshGame(world *engine.World) {
	vm.world = world
	vm.refreshGame(world)
}
