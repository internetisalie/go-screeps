# SB-3: Colony Dashboard

**Status:** Three-column local dashboard implemented. **Design reference:** [SB-3 wireframe](mockups/SB-3.jpg). **Running viewer:** [three colonies with a bookmarked room and a destroyed-tower preview](captures/sb-3-three-colonies.png); [last of ten cards expanded above the pinned sector map](captures/sb-3-ten-colonies.png). Captures use scratch review worlds. The Max-speed comparison and minimum-window-size check are still open.

**Artwork:** The original renders are 1254 × 1254 transparent PNGs, kept locally in `docs/art/sb-3/` and not in git. The [UI thumbnails](../internal/ui/art/) are sized for 2× displays: 160 × 160 for colonies and 192 × 192 for the destroyed tower. [Thumbnail size check](captures/sb-3-asset-preview.png): colonies at 40 and 80 px; tower at 96 px.

## Navigation and selection

The dashboard is a full-window view below the shared Empire Telemetry Bar. Put the building icon from the SB-3 heading in the view switcher, with the tooltip and accessible name **Colony Dashboard (F2)**. Show which view is active. The Tactical icon (F1) returns to the viewport. The playback controls continue to operate on the same session.

Show one card per colony room. Use a stable display order, initially by room name ascending. On first entry expand the first card. Clicking another card expands it, collapses the previous card, and brings the selection into view. Preserve selection by room name across ticks and view switches; if the room disappears, select the new first card. With no colonies, show an empty state. A Home badge is descriptive and has no effect on selection.

Keep the expanded colony, selected event, and tactical camera independent. Selecting a colony recenters the dashboard sector. Selecting an event previews it. Only an explicit jump changes the tactical room or camera.

## Layout contract

| Region | Contents | What stays put |
| --- | --- | --- |
| Left: room directory | Jump to Room; bookmarked, owned, and nearby rooms. A star toggles a bookmark; a room jump opens Tactical. | Search stays at the top; directory entries scroll. |
| Center: colony cards | Compact rows show room, owner, RCL, energy, creep count, and threat. The expanded row adds spawn HP, actual/desired roles, next spawn, and targets. | Cards keep their natural height. The list gets the space remaining above the map and scrolls independently. |
| Center: sector map | Fixed 5×5 sector centered on the selected colony, with active room and legend. Draw one labeled status tile per room. Clicking a tile focuses the dashboard sector; an owned tile also opens its card. Neither action changes the World camera. | Reserve the map and legend footprint at the bottom **before** laying out the cards. Adding colonies or expanding a card must not shrink or displace it. |
| Right: colony events | Category filters above a newest-first list. Each row shows tick, room, icon, message, and Jump. The selected event has a detail preview below. | Filters and preview stay visible while events scroll. New events do not steal the selection. |

Match the reference proportions: 16% directory, 46% center, 38% event feed. See the [revised viewer capture](captures/sb-3-sector-review.png). Verify at the supported minimum window size: an expanded card taller than its viewport must remain fully reachable by scrolling. Use existing viewer theme roles, event icons, and accessible controls. Compare card hierarchy, selection emphasis, map footprint, and feed density with the wireframe in the running viewer.

## Delivery slices

1. **Navigation, room-level data, and center column.** Add the Colonies view and a dashboard read model. Existing `BotSummary` is per bot: derive ownership, energy, RCL, spawn HP, and creep counts per room so a bot with two colonies gets two distinct cards. Use room memory for role goals and targets where available; show an unavailable value explicitly. Assemble the model at viewer refresh time and copy only the fields needed. Build the scrollable cards and pinned map together so their layout can be reviewed with real data.
2. **Directory, bookmarks, and map interaction.** Wire room search, bookmark toggles, directory rows to shared room navigation; sector tiles select within the dashboard. Persist bookmarks in `lua.ViewerState` through autosave, quicksave, and named snapshots. Older saves start with no bookmarks. Preserve the tactical camera on a simple round trip between views.
3. **Filtered feed and event preview.** Reuse the existing event feed and icons. Support All, Combat, Raid, RCL, Build, Danger, and Spawn. Give events stable selection identity; clear the preview if its event is filtered out or evicted. Extend `engine.WorldEvent` with actor and optional tile coordinates where producers know them. **Open in Viewport** jumps to the event's room; **Center Camera** additionally targets the tile and is available only when coordinates exist, including `(0,0)`.

## Acceptance and review

- Open from Tactical by mouse and by F2. Exercise zero, one, three, and ten colonies, including two owned by the same bot. Confirm deterministic first selection and no selection jumps as energy and creep counts change.
- Expand the last of ten cards and resize the window. Scroll to the bottom of its details. Confirm that the sector map, directory, and event preview stay in place.
- Bookmark a room, save, and reload. Filter to a combat event, preview it, then jump to the correct tactical room and tile. Exercise empty filters and events without coordinates.
- Keep dashboard reads on the viewer side. Run race checks for telemetry/session access; compare Max-speed behavior with Tactical using the same save. Capture the three-colony layout and the overflowing-list case under `docs/captures/` for visual review against SB-3.
