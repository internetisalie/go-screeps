# UC-1.6: Simulation Snapshots

**Status:** Implemented. In a local session, choose **Session → Simulation Snapshots…** in the Empire Telemetry Bar, or use **F5** to quicksave and **F9** to quickload. Named snapshots and the quick slot live in the user config directory under `go-screeps/snapshots/`, independently of the autosave path.

The [SB-5 wireframe](mockups/SB-5.jpg) groups three session-management tasks. Simulation Snapshots gets its own dialog over the map. The player can save a local simulation, identify a previous save, and resume it with the world, bot memories, camera, playback speed, and pause state restored. Restore uses the currently configured bot roster.

## 1. Prepare and activate a restored session

- Reuse `SaveState` and `LoadSaveFile` in `internal/lua/persist.go`. In `internal/ui/session.go`, separate preparing a runner from activating it. Decode the save, validate/import its world, attach the configured bots, and apply their memories to a candidate runner. Keep its tick loop and autosave disabled during preparation.
- If preparation fails, dispose of the candidate and report the error. The active session must remain playable at its current state.
- On success, stop and join the old tick loop, retire its pending viewer updates, switch the viewer to the candidate, and restore the saved viewer state before starting playback. Keep the active autosave destination independent of the file being loaded.
- **Acceptance:** Load while running and while paused. After each load, exactly one runner owns ticking and autosave; the previous session cannot publish a late update over the restored one.

## 2. Deliver the F5/F9 round trip

- Give F5 a dedicated quicksave slot. Atomically replace it and confirm the tick captured in the file. F9 restores that slot through the live-load path. An empty slot produces a message and leaves the session running.
- **Acceptance:** Quicksave at tick A, advance to B, and move the camera. Quickload and verify the world, bot memory, room, camera, speed, and pause state from A. Advance past an autosave boundary and verify the quicksave still contains A.

## 3. Add named snapshots and the dialog

- Add save, list, load, and delete operations in `internal/lua/snapshots.go`. Store snapshots in the user's config directory under `go-screeps/snapshots/`. Use stable file IDs separate from display names. Keep preview metadata with the payload so listing snapshots doesn't require importing worlds; preserve compatibility with existing autosave JSON.
- The **Simulation Snapshots** dialog lists name, tick, date, and size. Selecting a row shows rooms, creeps, and GCL. **Save As…** uses an inline name field. **Load Selected** returns to the restored world. Confirm overwrite and delete in place; Escape dismisses the dialog and returns keyboard focus to the map.
- **Acceptance:** Save two named worlds, distinguish them in the preview, load either one, and delete one without affecting the other. Loading and resuming a named snapshot must never turn it into the autosave file.

## Verification and delivery

Land live restore, F5/F9, and the named snapshot dialog as reviewable changes. Test repeated quickloads, corrupt input, bot initialization failure, and an interrupted overwrite that preserves the previous file. Run session and persistence tests under the race detector. Finish with a desktop smoke test of shortcuts, focus, confirmations, and error recovery.
