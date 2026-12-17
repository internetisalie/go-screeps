-- hub.lua: the hub creep, which carries between a colony's storage and terminal so the terminal
-- holds the energy and minerals Trade (trade.lua) deals with, and loads and empties the labs for
-- the colony's reactions (labs.lua), stocks and empties the factory (factory.lua), and stocks the
-- power spawn (power.lua).

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local Trade <const> = require("trade")
local Labs <const> = require("labs")
local Factory <const> = require("factory")
local Power <const> = require("power")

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
            local to = Hub.deliverTo(m.hubTo, res, storage, terminal)
            reach(creep, creep:transfer(to, res), to)
            return
        end
    end
    local rooms = screeps.Memory.rooms
    local rmem = (rooms and rooms[room.name]) or {}
    local job = Labs.hubJob(room, rmem, creep.store:getCapacity())
        or Factory.hubJob(room, rmem, creep.store:getCapacity())
        or Power.hubJob(room, creep.store:getCapacity())
    if job then
        m.hubTo = (job.to == storage and "storage") or (job.to == terminal and "terminal") or job.to.id
        reach(creep, creep:withdraw(job.from, job.res, job.amount), job.from)
        return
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

---Where the hub takes res: the store, lab, factory or power spawn it set out for (hubTo,
---"storage", "terminal" or its id), unless that cannot take it now; then the terminal, or the
---storage when the terminal is full.
---@param hubTo string|nil
---@param res string
---@param storage StructureStorage
---@param terminal StructureTerminal
---@return Structure
function Hub.deliverTo(hubTo, res, storage, terminal)
    local to = (hubTo == "storage" and storage) or terminal
    if hubTo and hubTo ~= "storage" and hubTo ~= "terminal" then
        local lab = screeps.Game.getObjectById(hubTo) --[[@as StructureLab|nil]]
        if lab and (res == "energy" or lab.mineralType == nil or lab.mineralType == res)
            and (lab.store:getFreeCapacity(res) or 0) > 0 then
            return lab
        end
    end
    if to.store:getFreeCapacity(res) <= 0 then
        to = (to == terminal) and storage or terminal
    end
    return to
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
