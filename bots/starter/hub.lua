-- hub.lua: the hub creep, which carries between a colony's storage and terminal so the terminal
-- holds the energy and minerals Trade (trade.lua) deals with.

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local Trade <const> = require("trade")

local Hub = {}

---Move to target if out of reach, else act on it.
---@param creep Creep
---@param code integer
---@param target RoomObject
local function reach(creep, code, target)
    if code == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, target)
    end
end

---One tick of the hub: deliver what it carries, else pick up the next job.
---@param creep Creep
function Hub.run(creep)
    local room = creep.room
    local storage, terminal = room.storage, room.terminal
    if not storage or not terminal then
        return
    end
    local m = creep.memory
    for res, amount in pairs(creep.store) do
        if amount > 0 then
            local to = m.hubTo == "storage" and storage or terminal
            if to.store:getFreeCapacity(res) <= 0 then
                to = (to == terminal) and storage or terminal
            end
            reach(creep, creep:transfer(to, res), to)
            return
        end
    end
    local res, toTerminal, amount = Trade.hubJob(storage, terminal, creep.store:getCapacity())
    if not res then
        if not creep.pos:isNearTo(storage) then
            Hive.moveTo(creep, storage)
        end
        return
    end
    local from = toTerminal and storage or terminal
    m.hubTo = toTerminal and "terminal" or "storage"
    reach(creep, creep:withdraw(from, res, amount), from)
end

---A hub body: CARRY with a MOVE for every two, up to 16 CARRY; it hardly walks.
---@param budget integer
---@return BodyPartType[]|nil
function Hub.body(budget)
    local P = screeps.PART
    if budget < 150 then
        return nil
    end
    local body = {}
    local cost, carries = 0, 0
    while cost + 150 <= budget and carries < 16 do
        table.insert(body, P.CARRY)
        table.insert(body, P.CARRY)
        table.insert(body, P.MOVE)
        cost, carries = cost + 150, carries + 2
    end
    return body
end

return Hub
