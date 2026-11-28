-- Staff the room's energy pipeline. Stationary miners need a source container
-- and enough capacity for a full miner body, and bring dedicated haulers.
-- Otherwise mobile harvesters supply the room, with a carrier when energy
-- has to be moved (controller level 2+, or dropped energy on the floor).
---@param sources integer
---@param containers integer
---@param capacity integer
---@param needsCarrier boolean
---@return {harvester: integer, miner: integer, hauler: integer}
return function(sources, containers, capacity, needsCarrier)
    if capacity >= 550 and containers >= 1 then
        local miner = math.min(sources, containers)
        return {
            miner = miner,
            harvester = containers < sources and 1 or 0,
            hauler = math.max(2, miner),
        }
    end
    return {
        miner = 0,
        harvester = math.min(3, math.max(2, sources)),
        hauler = needsCarrier and 1 or 0,
    }
end
