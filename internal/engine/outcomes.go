package engine

// ColonyOutput counts work committed by the engine, including neutral roads
// built by the colony. Enabled only for replay diagnostics, never persisted.
type ColonyOutput struct{ EnergyDelivered, BuildProgress, StructuresCompleted, UpgradeProgress, CreepsSpawned int64 }

func (w *World) TrackOutput() {
	w.Lock()
	defer w.Unlock()
	w.output = make(map[string]*ColonyOutput)
	for id := range w.Users {
		w.output[id] = new(ColonyOutput)
	}
}

func (w *World) ColonyOutput(id string) ColonyOutput {
	w.RLock()
	defer w.RUnlock()
	if o := w.output[id]; o != nil {
		return *o
	}
	return ColonyOutput{}
}
