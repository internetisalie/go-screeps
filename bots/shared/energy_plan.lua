-- Staff the room's energy pipeline. Once energy has to be carried (controller
-- level 2+, or dropped energy on the floor) and a miner body fits, every source
-- gets stationary miners and haulers fetch what they harvest: from the source's
-- container when there is one, otherwise from the pile their overflow drops
-- beside the source. Before that, mobile harvesters supply the room.
-- A mobile harvester spends most of its life walking, so drop-mining without
-- waiting for containers is what lets the room use its sources' output.
local plan = {}

-- WORK parts that drain a source as fast as it regenerates: 3000 energy every
-- 300 ticks at 2 energy per WORK part per tick.
plan.SOURCE_WORK = 5
-- Energy a drained source yields per tick.
plan.SOURCE_RATE = 10

-- PathFinder costs that give a loaded hauler's ticks per tile: a body of two CARRY to a MOVE
-- moves every tick on a road, every 2 on plain and every 10 in swamp. Empty, it moves every tick.
plan.ROUTE = { plainCost = 2, swampCost = 10 }
-- Haulers a source gets at most, whatever its route: each creep costs CPU, and far sources
-- get roads and larger bodies before more haulers.
plan.MAX_HAULERS_PER_SOURCE = 3

---WORK parts in a miner body for `budget` energy: WORK comes first, then one MOVE.
---@param budget integer
---@return integer
function plan.minerWork(budget)
    return math.max(2, math.min(plan.SOURCE_WORK, (budget - 50) // 100))
end

-- Small bodies need several miners to drain a source, as far as its tiles allow.
---Miners for one source while miner bodies are built for `capacity`.
---@param seats integer tiles a harvester can stand on beside the source
---@param capacity integer
---@return integer
function plan.minersPerSource(seats, capacity)
    return math.min(seats, -(-plan.SOURCE_WORK // plan.minerWork(capacity)))
end

---Haulers that carry every source's output to the spawn: each source's rate times its round
---trip is the energy on the way at any time.
---@param trips integer[] ticks for a hauler to go to each source and back loaded
---@param carry integer energy one hauler carries
---@return integer
function plan.haulers(trips, carry)
    if carry <= 0 then return 0 end
    local onTheWay = 0
    for _, t in ipairs(trips) do
        onTheWay = onTheWay + plan.SOURCE_RATE * t
    end
    return -(-onTheWay // carry)
end

---@param seats integer[] tiles a harvester can stand on, one entry per source
---@param containers integer
---@param capacity integer
---@param needsCarrier boolean
---@param trips? integer[] round trips to the sources, as for plan.haulers
---@param carry? integer energy a hauler built for `capacity` carries
---@return {harvester: integer, miner: integer, hauler: integer}
function plan.staff(seats, containers, capacity, needsCarrier, trips, carry)
    local sources = math.max(1, #seats)
    if capacity >= 300 and (needsCarrier or containers >= 1) then
        local miner = 0
        for _, n in ipairs(seats) do
            miner = miner + plan.minersPerSource(n, capacity)
        end
        return {
            miner = math.max(1, miner),
            harvester = 0,
            hauler = math.max(2, sources, math.min(plan.MAX_HAULERS_PER_SOURCE * sources, plan.haulers(trips or {}, carry or 0))),
        }
    end
    return {
        miner = 0,
        harvester = math.min(3, math.max(2, sources)),
        hauler = needsCarrier and 1 or 0,
    }
end

return plan
