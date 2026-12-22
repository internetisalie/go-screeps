-- Structures of one type in a room, and damaged structures, without
-- materializing every road and wall each tick. Structure ids live on the Lua
-- heap, which persists between ticks like Screeps' global and is rebuilt after
-- a restore. Both indexes come from one room.find(FIND_STRUCTURES) scan:
--   * the by-type index is refreshed every REFRESH ticks, or sooner when a
--     construction site known at the last scan is gone (completed, or removed
--     some other way): a site never becomes a structure unseen, even when a
--     new site is placed on the same tick;
--   * the damaged index holds repair candidates (see repairable) and is
--     refreshed every DAMAGE_RESCAN ticks, so a structure that decays past a
--     repair threshold is noticed within that many ticks.
-- Per-tick object lists are cached on the room table and always reflect live
-- hits, so a structure repaired since the scan drops out immediately.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")

-- A full FIND_STRUCTURES scan materializes every road and wall, so it is the
-- most expensive find a room has. Decay is slow (roads lose 2% per 1000 ticks)
-- and completed sites force a refresh, so both indexes rescan rarely.
local REFRESH <const> = 50
local DAMAGE_RESCAN <const> = 50
-- Repair thresholds used by every consumer: builders, towers, remote builders
-- and the roster. Walls are never repair candidates; ramparts are until they
-- reach the highest builder rampart cap.
local REPAIR_RATIO <const> = 0.85
local RAMPART_CAP <const> = 50000

---@param s Structure
local function repairable(s)
    if not (s.hits and s.hitsMax and s.hitsMax > 0 and s.hits < s.hitsMax) then
        return false
    end
    local stype = s.structureType
    if stype == screeps.STRUCTURE.WALL then
        return false
    elseif stype == screeps.STRUCTURE.RAMPART then
        return s.hits < RAMPART_CAP
    end
    return s.hits < s.hitsMax * REPAIR_RATIO
end

---@class StructureIndex
---@field at integer
---@field damagedAt integer
---@field sites table<string, true> construction site ids at the last scan
---@field byType table<string, string[]>
---@field damaged string[]

local index = {} ---@type table<string, StructureIndex>
local tickKey <const> = {} -- per-tick lists live on the room table
local damagedKey <const> = {}
local sitesKey <const> = {}

---@param room Room
---@return table<string, true>
local function siteIds(room)
    local ids = room[sitesKey]
    if not ids then
        ids = {}
        for _, site in ipairs(scanRoom(room, screeps.FIND.CONSTRUCTION_SITES)) do
            ids[site.id] = true
        end
        room[sitesKey] = ids
    end
    return ids
end

---@param known table<string, true>
---@param current table<string, true>
local function siteGone(known, current)
    for id in pairs(known) do
        if not current[id] then
            return true
        end
    end
    return false
end

---@param room Room
---@param now integer
---@param sites table<string, true>
---@return StructureIndex
local function scan(room, now, sites)
    local byType, damaged = {}, {}
    for _, s in ipairs(scanRoom(room, screeps.FIND.STRUCTURES)) do
        local ids = byType[s.structureType]
        if not ids then
            ids = {}
            byType[s.structureType] = ids
        end
        ids[#ids + 1] = s.id
        if repairable(s) then
            damaged[#damaged + 1] = s.id
        end
    end
    local entry = { at = now, damagedAt = now, sites = sites, byType = byType, damaged = damaged }
    index[room.name] = entry
    return entry
end

---@param room Room
---@param forDamage boolean
---@return StructureIndex
local function refresh(room, forDamage)
    local now = screeps.Game.time or 0
    local sites = siteIds(room)
    local entry = index[room.name]
    if entry and now < entry.at + REFRESH and not siteGone(entry.sites, sites)
        and not (forDamage and now >= entry.damagedAt + DAMAGE_RESCAN) then
        entry.sites = sites
        return entry
    end
    return scan(room, now, sites)
end

---@param ids string[]|nil
---@param keep? fun(s: Structure): boolean|nil
---@return Structure[]
local function materialize(ids, keep)
    local list = {}
    if ids then
        for _, id in ipairs(ids) do
            local obj = screeps.Game.getObjectById(id) --[[@as Structure|nil]]
            if obj and (not keep or keep(obj)) then
                list[#list + 1] = obj
            end
        end
    end
    return list
end

local M = {}

---Repair candidates in `room`: ramparts below RAMPART_CAP and other non-wall
---structures below REPAIR_RATIO of hitsMax, as of this tick.
---@param room Room
---@return Structure[]
function M.damaged(room)
    local list = room[damagedKey]
    if not list then
        list = materialize(refresh(room, true).damaged, repairable)
        room[damagedKey] = list
    end
    return list
end

---Structures of one type in `room`.
---@param room Room
---@param structureType string
---@return Structure[]
function M.ofType(room, structureType)
    local cache = room[tickKey]
    if not cache then
        cache = {}
        room[tickKey] = cache
    end
    local list = cache[structureType]
    if not list then
        list = materialize(refresh(room, false).byType[structureType])
        cache[structureType] = list
    end
    return list
end

return setmetatable(M, {
    __call = function(_, room, structureType)
        return M.ofType(room, structureType)
    end,
})
