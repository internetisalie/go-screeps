package lua

import (
	"log"
	"time"
)

// SetTickTimingWindow logs wall-clock timings every n completed ticks. Zero disables reporting.
func (r *LocalRunner) SetTickTimingWindow(n int) {
	if n <= 0 {
		r.timings.Store(nil)
		return
	}
	r.timings.Store(&tickWindow{size: n})
}

type tickWindow struct {
	size, count, saves                                               int
	start                                                            time.Time
	lock, bots, world, summaries, saveChecks, saveTotal, slowestSave time.Duration
}

func (r *LocalRunner) stepTimed(w *tickWindow, start time.Time) {
	locked := time.Now()
	r.runBotsLocked()
	botsDone := time.Now()
	r.world.Step()
	worldDone := time.Now()
	r.refreshSummariesLocked()
	summariesDone := time.Now()
	saved := r.autosaveLocked()
	end := time.Now()
	if w.start.IsZero() {
		w.start = start
	}
	w.count++
	w.lock += locked.Sub(start)
	w.bots += botsDone.Sub(locked)
	w.world += worldDone.Sub(botsDone)
	w.summaries += summariesDone.Sub(worldDone)
	save := end.Sub(summariesDone)
	w.saveChecks += save
	if saved {
		w.saves++
		w.saveTotal += save
		w.slowestSave = max(w.slowestSave, save)
	}
	if w.count == w.size {
		w.report(end)
		*w = tickWindow{size: w.size, start: end}
	}
}

func (w *tickWindow) report(end time.Time) {
	n := time.Duration(w.count)
	elapsed := end.Sub(w.start)
	busy := w.lock + w.bots + w.world + w.summaries + w.saveChecks
	log.Printf("ticks=%d tps=%.1f wall/tick=%v lock=%v bots=%v world=%v summaries=%v autosave=%v between=%v saves=%d save_total=%v save_max=%v", w.count, float64(w.count)/elapsed.Seconds(), elapsed/n, w.lock/n, w.bots/n, w.world/n, w.summaries/n, w.saveChecks/n, (elapsed-busy)/n, w.saves, w.saveTotal, w.slowestSave)
}
