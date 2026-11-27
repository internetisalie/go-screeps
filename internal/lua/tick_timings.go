package lua

import (
	"context"
	"log"
	"runtime/pprof"
	"time"

	"go-screeps/internal/engine"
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
	perBot                                                           []botSample
	size, count, saves                                               int
	start                                                            time.Time
	lock, bots, world, summaries, saveChecks, saveTotal, slowestSave time.Duration
}

type botSample struct {
	name       string
	labels     pprof.LabelSet
	total      time.Duration
	finished   time.Time
	runs, last int
}

func (s *botSample) run(vm *BotVM, world *engine.World) {
	if s.runs == 0 {
		s.name = vm.Username
		s.labels = pprof.Labels("bot", s.name)
	}
	start := time.Now()
	pprof.Do(context.Background(), s.labels, func(context.Context) { _ = vm.RunTick(world) })
	s.finished = time.Now()
	s.total += s.finished.Sub(start)
	s.runs++
}

func (w *tickWindow) recordLastBot() {
	if len(w.perBot) == 0 {
		return
	}
	last := 0
	for i := range w.perBot {
		if w.perBot[i].finished.After(w.perBot[last].finished) {
			last = i
		}
	}
	w.perBot[last].last++
}

func (r *LocalRunner) stepTimed(w *tickWindow, start time.Time) {
	locked := time.Now()
	for len(w.perBot) < len(r.bots) {
		w.perBot = append(w.perBot, botSample{})
	}
	r.runBotsLocked(w.perBot)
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
	w.recordLastBot()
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
	for _, b := range w.perBot {
		log.Printf("bot=%q runs=%d wall/run=%v finished_last=%d", b.name, b.runs, b.total/time.Duration(b.runs), b.last)
	}
}
