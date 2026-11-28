package ui

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/bankai-tensei/gowaku"
)

// refreshScheduler coalesces background notifications onto the UI thread.
type refreshScheduler struct {
	ctx        context.Context
	apply      func()
	uiPending  atomic.Bool
	uiTrailing atomic.Bool
	uiDirty    atomic.Bool
	lastUISync atomic.Int64 // unix nanos of last UI snapshot apply
	interval   atomic.Int64 // world snapshots; input and animation use their own repaint paths
}

func (s *refreshScheduler) request() {
	if s.ctx.Err() != nil {
		return
	}
	// Coalesce UI refreshes (leading + trailing) so high-speed simulation never backlogs
	// Cocoa/Metal VSync while guaranteeing the latest snapshot is never silently dropped.
	minInterval := max(int64(16*time.Millisecond), s.interval.Load())
	elapsed := time.Now().UnixNano() - s.lastUISync.Load()
	if elapsed < minInterval {
		if s.uiTrailing.CompareAndSwap(false, true) {
			delay := time.Duration(minInterval - elapsed)
			time.AfterFunc(delay, func() {
				s.uiTrailing.Store(false)
				s.request()
			})
		}
		return
	}
	s.uiDirty.Store(true)
	if !s.uiPending.CompareAndSwap(false, true) {
		return
	}
	gowaku.Post(func() {
		if s.ctx.Err() != nil {
			s.uiPending.Store(false)
			return
		}
		s.uiDirty.Store(false)
		s.lastUISync.Store(time.Now().UnixNano())
		s.apply()
		s.uiPending.Store(false)
		if s.uiDirty.Load() {
			s.request()
		}
	})
}
