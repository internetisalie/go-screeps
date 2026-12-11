-- compose.lua: a bot's tick loop built from strategy modules (docs/strategy.md).
--
-- A module owns one concern: its roles (body, run, spawn priority) and, per owned room, what it
-- reads (sense), how many of each role it wants (wants), what must spawn ahead of the roster
-- (urgent), its room work (run) and its decision log (report). The composer counts each room's
-- creeps by role, runs every module's hooks in the composition's order, and spawns one creep per
-- room: the most urgent request, else the role first by priority that has fewer creeps alive
-- than wanted. It saves for that creep when it cannot afford it and spawns nothing below it.
local screeps = require('screeps')
local Hive = require('hive')

---@class StrategyRole
---@field priority integer              -- lower spawns first; bands in docs/strategy.md
---@field body fun(budget: integer, ctx: table): BodyPartType[]|nil
---@field run fun(creep: Creep)
---@field minCost? integer              -- the energy a body needs at least, for "saving for"
---@field prespawn? integer             -- a creep this close to death no longer counts
---@field deferrable? boolean           -- skips its turn when the bucket is critical
---@field spawnMemory? fun(ctx: table): table|nil -- added to a new creep's memory

---@class SpawnRequest
---@field role string
---@field priority integer
---@field budget? integer|"available" -- energy to build the body from; default the room's capacity
---@field memory? table               -- added to the new creep's memory

---@class StrategyModule
---@field name string
---@field roles? table<string, StrategyRole>
---@field adopt? fun(parts: table<string, integer>, creep: Creep): string|nil
---@field sense? fun(ctx: table)
---@field wants? fun(ctx: table, energyCap: integer): table<string, integer>|nil
---@field urgent? fun(ctx: table, energyAvail: integer, energyCap: integer): SpawnRequest[]|nil
---@field decorate? fun(ctx: table, role: string, body: BodyPartType[], memory: table)
---@field run? fun(ctx: table)
---@field report? fun(ctx: table)

---@class Composition
---@field modules StrategyModule[]
---@field defaultRole string           -- the role of a creep with none that no module adopts
---@field newRoom fun(room: Room): table -- the room's context: room, rcl, memory at least
---@field primarySpawn fun(room: Room): StructureSpawn|nil
---@field roster? fun(memory: table, room: string, urgent: boolean, work: fun()) -- how often wants run
---@field everyRoom? fun(room: Room)   -- for each visible room, owned or not
---@field isOwned? fun(room: Room): boolean -- whether the bot runs the room; default its controller or a spawn
---@field plan? fun(ctx: table): boolean -- background planning slice, done when true
---@field planPeriod? integer
---@field background? fun(memory: Memory, game: Game) -- after planning, when the bucket allows
---@field bucketSave? integer           -- below it, no background planning
---@field bucketCritical? integer       -- below it, deferrable roles skip their turn
---@field afterTick? fun(game: Game, memory: Memory)

local Compose = {}

---The composition's roles by name, refusing a role two modules claim.
local function rolesOf(modules)
    local roles, owner, order = {}, {}, {}
    for _, m in ipairs(modules) do
        for name, spec in pairs(m.roles or {}) do
            if owner[name] then
                error(string.format("compose: role %s is claimed by %s and %s", name, owner[name], m.name))
            end
            roles[name], owner[name] = spec, m.name
            order[#order + 1] = name
        end
    end
    -- By priority, then by name: the order the arbiter walks the roster in.
    table.sort(order, function(a, b)
        local pa, pb = roles[a].priority, roles[b].priority
        if pa ~= pb then return pa < pb end
        return a < b
    end)
    return roles, order
end

local function bodyCost(body)
    local total = 0
    for _, part in ipairs(body) do
        total = total + (screeps.COST[part] or 0)
    end
    return total
end

---Every role at zero, and total.
local function zeroCounts(order)
    local counts = { total = 0 }
    for _, role in ipairs(order) do counts[role] = 0 end
    return counts
end

---Each home room's creeps by role, those about to die (within their role's prespawn) left out.
local function countByHome(game, roles, order, defaultRole)
    local byHome = {}
    for _, creep in pairs(game.creeps or {}) do
        local home = (creep.memory and creep.memory.room) or (creep.room and creep.room.name)
        if home then
            local counts = byHome[home]
            if not counts then
                counts = zeroCounts(order)
                byHome[home] = counts
            end
            counts.total = counts.total + 1
            local role = (creep.memory and creep.memory.role) or defaultRole
            local spec = roles[role]
            local lead = spec and spec.prespawn
            local expiring = lead and (not creep.spawning) and creep.ticksToLive and creep.ticksToLive <= lead
            if counts[role] ~= nil and not expiring then
                counts[role] = counts[role] + 1
            end
        end
    end
    return byHome
end

---A creep's body as counts by part type.
local function partCounts(creep)
    local parts = {}
    for _, part in ipairs(creep.body or {}) do
        local t = (type(part) == "table" and part.type) or part
        parts[t] = (parts[t] or 0) + 1
    end
    return parts
end

---Give each creep without a role the first role a module recognises in its body.
local function adopt(game, modules, defaultRole)
    for _, creep in pairs(game.creeps or {}) do
        if creep.memory and creep.memory.role == nil then
            local parts, role = partCounts(creep), nil
            for _, m in ipairs(modules) do
                role = m.adopt and m.adopt(parts, creep)
                if role then break end
            end
            creep.memory.role = role or defaultRole
            if creep.memory.room == nil and creep.room then
                creep.memory.room = creep.room.name
            end
            if creep.memory.working == nil then
                creep.memory.working = false
            end
        end
    end
end

---Drop the memory of dead creeps and start the tables the bots use.
local function cleanupMemory(game, memory)
    if not memory.creeps then
        memory.creeps = {}
    else
        for name in pairs(memory.creeps) do
            if not (game.creeps and game.creeps[name]) then
                memory.creeps[name] = nil
            end
        end
    end
    memory.rooms = memory.rooms or {}
    memory.roomIntel = memory.roomIntel or {}
end

---Whether the roster kept in memory lacks a role: one saved before the role was added.
local function rosterStale(desired, order)
    if not desired then return true end
    for _, role in ipairs(order) do
        if desired[role] == nil then return true end
    end
    return false
end

---Refresh the room's roster, when due, from every module's wants.
local function refreshRoster(c, ctx, energyCap)
    local rmem = ctx.memory
    local threat = ctx.facts.threatLevel
    local urgent = rosterStale(rmem.desiredRoles, c.order) or rmem.rosterLevel ~= ctx.rcl
        or rmem.rosterCapacity ~= energyCap or rmem.rosterThreat ~= threat
    local work = function()
        local desired = {}
        for _, role in ipairs(c.order) do desired[role] = 0 end
        for _, m in ipairs(c.modules) do
            for role, n in pairs((m.wants and m.wants(ctx, energyCap)) or {}) do
                desired[role] = n
            end
        end
        rmem.desiredRoles = desired
        rmem.rosterLevel, rmem.rosterCapacity, rmem.rosterThreat = ctx.rcl, energyCap, threat
    end
    if c.roster then
        c.roster(rmem, ctx.room.name, urgent, work)
    else
        work()
    end
end

---The room's next spawn: the most urgent request, else the first role short of its roster.
local function nextRequest(c, ctx, energyAvail, energyCap)
    local best = nil
    for _, m in ipairs(c.modules) do
        for _, r in ipairs((m.urgent and m.urgent(ctx, energyAvail, energyCap)) or {}) do
            if not best or r.priority < best.priority then best = r end
        end
    end
    local desired, counts = ctx.memory.desiredRoles or {}, ctx.counts
    for _, role in ipairs(c.order) do
        local spec = c.roles[role]
        if best and best.priority <= spec.priority then break end
        if (counts[role] or 0) < (desired[role] or 0) then
            return { role = role, priority = spec.priority }
        end
    end
    return best
end

---Spawn the room's next creep, or say why not, in the room's nextSpawn for the viewer.
local function spawnNext(c, ctx)
    local room, rmem = ctx.room, ctx.memory
    local energyAvail = room.energyAvailable or 0
    local energyCap = math.max(energyAvail, room.energyCapacityAvailable or energyAvail)
    refreshRoster(c, ctx, energyCap)

    -- The goal's progress for the viewer's bot card: energy saved toward the next body, or
    -- ticks of the body spawning. Cleared for goals without one.
    rmem.nextSpawnHave, rmem.nextSpawnNeed = nil, nil
    local spawn = c.primarySpawn(room)
    if not spawn then
        rmem.nextSpawn = "no spawn"
        return
    end
    if spawn.spawning then
        local sname = (type(spawn.spawning) == "table" and spawn.spawning.name) or nil
        rmem.nextSpawn = sname and ("spawning " .. tostring(sname)) or "spawning"
        local need = type(spawn.spawning) == "table" and spawn.spawning.needTime
        if need and need > 0 then
            rmem.nextSpawnHave, rmem.nextSpawnNeed = need - (spawn.spawning.remainingTime or 0), need
        end
        return
    end

    local req = nextRequest(c, ctx, energyAvail, energyCap)
    if not req then
        rmem.nextSpawn = "idle (economy full)"
        return
    end
    local role, spec = req.role, c.roles[req.role]
    local budget = req.budget or energyCap
    if budget == "available" then budget = energyAvail end
    local body = spec.body(budget, ctx)
    if not body then
        rmem.nextSpawn = "saving for " .. role
        rmem.nextSpawnHave, rmem.nextSpawnNeed = energyAvail, spec.minCost or 200
        return
    end
    local cost = bodyCost(body)
    if energyAvail < cost then
        rmem.nextSpawn = "saving for " .. role
        rmem.nextSpawnHave, rmem.nextSpawnNeed = energyAvail, cost
        return
    end

    local mem = { role = role, room = room.name, working = false }
    local extra = req.memory or (spec.spawnMemory and spec.spawnMemory(ctx))
    for k, v in pairs(extra or {}) do mem[k] = v end
    for _, m in ipairs(c.modules) do
        if m.decorate then m.decorate(ctx, role, body, mem) end
    end
    local name = role .. "_" .. tostring(screeps.Game.time or 0)
    local res = spawn:spawnCreep(body, name, { memory = mem })
    rmem.nextSpawn = (res == screeps.OK) and ("spawning " .. role) or ("waiting to spawn " .. role)
end

---One owned room's tick: every module's sense, the spawn, then every module's run and report.
local function runRoom(c, ctx)
    for _, m in ipairs(c.modules) do
        if m.sense then m.sense(ctx) end
    end
    spawnNext(c, ctx)
    for _, m in ipairs(c.modules) do
        if m.run then m.run(ctx) end
    end
    for _, m in ipairs(c.modules) do
        if m.report then m.report(ctx) end
    end
end

---Whether the bot owns room: its controller, or a spawn of its own in it.
local function owned(room)
    if room.controller and room.controller.my then return true end
    local spawns = room.find and room:find(screeps.FIND.MY_SPAWNS)
    return spawns ~= nil and #spawns > 0
end

---The bucket policy's notice, when its state changes.
local function noticeBucket(c, memory, bucket)
    local state = (bucket < c.bucketCritical and "critical") or (bucket < c.bucketSave and "saving") or nil
    local msg = "CPU bucket recovered: all work resumed"
    if state == "critical" then
        msg = string.format("WARN: CPU bucket %d below %d: %s skip their turns", bucket, c.bucketCritical, c.deferred)
    elseif state == "saving" then
        msg = string.format("WARN: CPU bucket %d below %d: background room planning paused", bucket, c.bucketSave)
    end
    Hive.notice(memory, "bucket", state, msg)
end

---Build the bot's loop from a composition.
---@param spec Composition
---@return { loop: fun(game: Game, memory: Memory), roles: table<string, StrategyRole> }
function Compose.bot(spec)
    local c = setmetatable({}, { __index = spec })
    c.roles, c.order = rolesOf(spec.modules)
    c.bucketSave = spec.bucketSave or -math.huge
    c.bucketCritical = spec.bucketCritical or -math.huge
    c.isOwned = spec.isOwned or owned
    local deferred = {}
    for _, role in ipairs(c.order) do
        if c.roles[role].deferrable then deferred[#deferred + 1] = role end
    end
    table.sort(deferred)
    c.deferred = table.concat(deferred, ", ")
    local function loop(game, memory)
        cleanupMemory(game, memory)
        adopt(game, c.modules, c.defaultRole)
        local byHome = countByHome(game, c.roles, c.order, c.defaultRole)
        local colonies = {}
        for _, room in pairs(game.rooms or {}) do
            if c.everyRoom then c.everyRoom(room) end
            if c.isOwned(room) then
                local ctx = c.newRoom(room)
                ctx.counts = byHome[room.name] or zeroCounts(c.order)
                ctx.facts = ctx.facts or {}
                runRoom(c, ctx)
                colonies[#colonies + 1] = ctx
            end
        end
        local bucket = (game.cpu and game.cpu.bucket) or math.huge
        local critical = bucket < c.bucketCritical
        for _, creep in pairs(game.creeps or {}) do
            local role = creep.memory and creep.memory.role
            local rs = c.roles[role] or c.roles[c.defaultRole]
            if rs and not (critical and c.roles[role] and c.roles[role].deferrable) then
                rs.run(creep)
            end
        end
        if bucket >= c.bucketSave then
            if c.plan then Hive.maintain(memory, game, colonies, c.plan, c.planPeriod or 25) end
            if c.background then c.background(memory, game) end
        end
        if game.cpu and spec.bucketSave then noticeBucket(c, memory, bucket) end
        if c.afterTick then c.afterTick(game, memory) end
    end
    return { loop = loop, roles = c.roles }
end

return Compose
