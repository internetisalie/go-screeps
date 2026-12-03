-- Stalled construction sites. A site nobody builds still counts against the
-- 100-site limit and keeps its tile: a remote room given up on, a tile the
-- planner moved away from, a spawn site whose pioneers died. Every
-- SWEEP_PERIOD ticks the bot notes each of its sites' progress, and removes a
-- site whose progress has not moved for STALE_TICKS. Removing gives back half
-- the progress as energy on the tile, and the planner places the site again
-- if it still wants it.
local screeps <const> = require("screeps")

local SWEEP_PERIOD <const> = 100
local STALE_TICKS <const> = 5000

local M = {}

---Note every site's progress and remove the stalled ones. Memory.siteSweep
---holds, per site id, the progress last seen and the tick it changed.
---@param memory Memory
---@param game Game
---@return integer removed
function M.run(memory, game)
    local now = game.time or 0
    local st = memory.siteSweep or { next = now }
    memory.siteSweep = st
    if now < (st.next or 0) then
        return 0
    end
    st.next = now + SWEEP_PERIOD
    local seen = st.sites or {}
    local live = {}
    local removed = 0
    for id, site in pairs(game.constructionSites or {}) do
        local rec = seen[id]
        if not rec or rec.p ~= site.progress then
            seen[id] = { p = site.progress, t = now }
            live[id] = true
        elseif now - rec.t >= STALE_TICKS and site:remove() == screeps.OK then
            removed = removed + 1
        else
            live[id] = true
        end
    end
    for id in pairs(seen) do
        if not live[id] then
            seen[id] = nil
        end
    end
    st.sites = seen
    if removed > 0 then
        print(string.format("Removed %d construction site(s) with no progress in %d ticks", removed, STALE_TICKS))
    end
    return removed
end

return M
