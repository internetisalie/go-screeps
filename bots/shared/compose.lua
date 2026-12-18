-- compose.lua: a bot's tick loop built from strategy modules (docs/strategy.md).
--
-- A module owns one concern: its roles (body, run), and per owned room what it reads (sense), how
-- many of each role it wants alive (wants), what it asks to spawn, its room work (run) and its
-- decision log (report). The composer counts each room's creeps by role, runs every module's hooks
-- in the composition's order, and spawns by the composition's arbiter:
--
-- - fixed: one creep per room, the most urgent of the modules' `urgent` requests, else the role
--   first by priority with fewer creeps alive than wanted; it saves for that creep and spawns
--   nothing below it.
-- - scoring: on every idle spawn, the modules' `requests`: due needs by loss, then the best want
--   that no reserved need forbids.
--
-- The annotations below are the contract; docs/strategy.md quotes them (bots/annotations_test.go).

---@class RoomFacts
---@field threatLevel? integer    -- defence: 0 when the room is safe
---@field income? number          -- economy: energy per tick its sources give; scoring reservations refill at it
---@field raiding? boolean        -- assault or raid: a wave is out; the economy holds back extra upgraders
---@field claimMinerals? boolean  -- market: mine and keep minerals
---@field contestDeposits? boolean -- market: send deposit harvesters to contested deposits
---@field powerBanks? boolean     -- powerbanks: the module is in the mix
---@field scoutNeighbours? boolean -- remotes: keep the neighbours' intel fresh, for choosing the remote room
---@field explore? boolean        -- raid: explore unowned rooms for a raid target
---@field reserve? table<string, integer> -- market: the stock its sell orders hold, set in run

---@class RoomContext
---@field room Room
---@field rcl integer
---@field memory table             -- the room's memory; desiredRoles is the roster
---@field facts RoomFacts          -- written by sense, read by the rest
---@field counts table<string, integer> -- creeps alive by role, those within their prespawn left out
---@field ttls table<string, integer[]> -- ticks to live of those counted, by role

---@class StrategyModule
---@field name string
---@field roles? table<string, StrategyRole>          -- the roles it owns
---@field provides? string[]                         -- the facts it sets (sense, or run before a later module reads it)
---@field needs? string[]                            -- facts or roles it cannot work without, from another module in the mix
---@field adopt? fun(parts: table<string, integer>, creep: Creep): string|nil -- a role for a creep without one, by its body
---@field sense? fun(c: RoomContext)                  -- reads the room, sets c.facts; towers, links
---@field wants? fun(c: RoomContext, energyCap: integer): table<string, integer>|nil -- how many of its roles it wants alive
---@field urgent? fun(c: RoomContext, energyAvail: integer, energyCap: integer): UrgentRequest[]|nil -- fixed: spawns ahead of the roster
---@field requests? fun(c: RoomContext, energyAvail: integer, energyCap: integer): SpawnRequest[]|nil -- scoring: its needs and wants
---@field decorate? fun(c: RoomContext, role: string, body: BodyPartType[], memory: table) -- adds to any new creep's memory (boosts)
---@field run? fun(c: RoomContext)                    -- labs, trade: room work after spawning
---@field report? fun(c: RoomContext)                 -- the decision log

---@class StrategyRole
---@field priority? integer          -- fixed: lower spawns first; bands in docs/strategy.md
---@field body fun(budget: integer, c: RoomContext): BodyPartType[]|nil
---@field run fun(creep: Creep)
---@field minCost? integer           -- shown while saving when no body fits yet
---@field prespawn? integer          -- a creep this close to death no longer counts
---@field deferrable? boolean        -- skips its turn when the bucket is critical
---@field spawnMemory? fun(c: RoomContext): table|nil -- added to a new creep's memory (targetRoom)

---@class UrgentRequest
---@field role string
---@field priority integer
---@field budget? integer|"available" -- default the room's capacity
---@field memory? table               -- in place of the role's spawnMemory (aidFrom)

---@class SpawnRequest
---@field role string
---@field kind "need"|"want"
---@field reason string             -- for the decision log and the viewer's next-spawn line
---@field loss? number              -- need: energy per tick lost while it is unmet
---@field from? integer             -- need: ticks until it is due; 0 or nil = now
---@field value? number|fun(body: BodyPartType[]): number -- want: energy per tick it adds once working
---@field travel? integer           -- want: ticks to reach where it works
---@field budget? integer|"available" -- default the room's capacity
---@field memory? table               -- in place of the role's spawnMemory

---@class Composition
---@field modules StrategyModule[]
---@field defaultRole? string          -- the role of a creep with none that no module adopts; none: it idles
---@field newRoom fun(room: Room): RoomContext -- room, rcl and memory at least; the composer adds the rest
---@field arbiter? "fixed"|"scoring"   -- default fixed
---@field primarySpawn fun(room: Room): StructureSpawn|nil -- fixed: the spawn it uses; scoring: the default spawns
---@field spawns? fun(room: Room): StructureSpawn[] -- scoring: the room's spawns, primary first; default the primary
---@field starveAfter? integer         -- scoring: ticks a want may go unmet before a warning; default 3000
---@field roster? fun(memory: table, room: string, urgent: boolean, work: fun()) -- how often wants run
---@field everyRoom? fun(room: Room)   -- for each visible room, owned or not
---@field isOwned? fun(room: Room): boolean -- whether the bot runs the room; default its controller or a spawn
---@field plan? fun(c: RoomContext): boolean -- background planning slice, done when true
---@field planPeriod? integer          -- default 25
---@field background? fun(memory: Memory, game: Game) -- after planning, when the bucket allows
---@field bucketSave? integer           -- below it, no background planning
---@field bucketCritical? integer       -- below it, deferrable roles skip their turn
---@field afterTick? fun(game: Game, memory: Memory)
---@field namePrefix? string          -- before each new creep's name
---@field homeOf? fun(creep: Creep): string|nil -- the room a creep counts for; default memory.room, else where it is
---@field adoptUnknown? boolean       -- re-adopt a creep whose role no module owns (one another bot spawned)

local screeps = require('screeps')
local Hive = require('hive')
local check = require('compose_check')

local Compose = {}

---How many parts of type part body has.
function Compose.parts(body, part)
    local n = 0
    for _, p in ipairs(body) do
        if p == part then n = n + 1 end
    end
    return n
end

---How many more creeps of role the room's roster wants than it has.
function Compose.short(c, role)
    local desired = (c.memory.desiredRoles or {})[role] or 0
    return math.max(0, desired - (c.counts[role] or 0))
end

---A need: a creep whose absence loses loss energy per tick, from ticks from now (0 or nil: now).
---@param role string
---@param loss number
---@param reason string
---@param opts? { from?: integer, budget?: integer|"available", memory?: table }
---@return SpawnRequest
function Compose.need(role, loss, reason, opts)
    local r = { role = role, kind = "need", loss = loss, reason = reason }
    for k, v in pairs(opts or {}) do r[k] = v end
    return r
end

---A want: a creep that adds value energy per tick (a number, or a function of its body).
---@param role string
---@param value number|fun(body: BodyPartType[]): number
---@param reason string
---@param opts? { travel?: integer, budget?: integer|"available", memory?: table }
---@return SpawnRequest
function Compose.want(role, value, reason, opts)
    local r = { role = role, kind = "want", value = value, reason = reason }
    for k, v in pairs(opts or {}) do r[k] = v end
    return r
end

---Append n copies of the request made by mk(i) to list.
function Compose.add(list, n, mk)
    for i = 1, n do list[#list + 1] = mk(i) end
    return list
end

---The composition's roles by name; compose_check has refused a role two modules claim.
local function rolesOf(modules)
    local roles, order = {}, {}
    for _, m in ipairs(modules) do
        for name, spec in pairs(m.roles or {}) do
            roles[name] = spec
            order[#order + 1] = name
        end
    end
    -- By priority, then by name: the order the arbiter walks the roster in.
    table.sort(order, function(a, b)
        local pa, pb = roles[a].priority or 0, roles[b].priority or 0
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

---Each home room's creeps by role, those about to die (within their role's prespawn) left out,
---and the ticks to live of those counted, by role, for needs that look ahead.
local function countByHome(game, roles, order, defaultRole, homeOf)
    local byHome, ttls = {}, {}
    for _, creep in pairs(game.creeps or {}) do
        local home
        if homeOf then
            home = homeOf(creep)
        else
            home = (creep.memory and creep.memory.room) or (creep.room and creep.room.name)
        end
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
                if creep.ticksToLive and not creep.spawning then
                    local t = ttls[home] or {}
                    ttls[home] = t
                    t[role] = t[role] or {}
                    table.insert(t[role], creep.ticksToLive)
                end
            end
        end
    end
    return byHome, ttls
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
local function adopt(game, modules, defaultRole, roles)
    for _, creep in pairs(game.creeps or {}) do
        if roles and creep.memory and creep.memory.role ~= nil and not roles[creep.memory.role] then
            creep.memory.role = nil
        end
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

---Ask spawn for req's creep with body: its memory is the role's and room's, the request's
---(or the role's spawnMemory), and every module's decorations. suffix keeps names apart when
---a room spawns more than one creep in a tick.
local function spawnOne(c, ctx, spawn, req, body, suffix)
    local spec = c.roles[req.role]
    local mem = { role = req.role, room = ctx.room.name, working = false }
    local extra = req.memory or (spec.spawnMemory and spec.spawnMemory(ctx))
    for k, v in pairs(extra or {}) do mem[k] = v end
    for _, m in ipairs(c.modules) do
        if m.decorate then m.decorate(ctx, req.role, body, mem) end
    end
    local name = (c.namePrefix or "") .. req.role .. "_" .. tostring(screeps.Game.time or 0) .. suffix
    return spawn:spawnCreep(body, name, { memory = mem })
end

---Spawn the room's next creep by the fixed order, or say why not, in the room's nextSpawn
---for the viewer.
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

    local res = spawnOne(c, ctx, spawn, req, body, "")
    rmem.nextSpawn = (res == screeps.OK) and ("spawning " .. role) or ("waiting to spawn " .. role)
end

-- The scoring arbiter (docs/strategy.md, Scoring): needs before wants. A need is due when its
-- `from` is 0 or less; due needs go by loss, largest first. A need still to come is a
-- reservation: no want may take the spawn time or energy it will need. Wants go by value over
-- the life the creep has left after spawning and travel, per energy.

local LOOKAHEAD_IDLE <const> = "idle (economy full)"

---The ticks a body takes to spawn and the life it gets.
local function spawnTicks(body)
    return #body * 3
end

local function lifeOf(body)
    for _, part in ipairs(body) do
        if part == "claim" then return 600 end
    end
    return 1500
end

---Build req's body from its budget, with its cost and spawn time; nil body when none fits.
local function prepare(c, ctx, req, energyAvail, energyCap)
    local spec = c.roles[req.role]
    local budget = req.budget or energyCap
    if budget == "available" then budget = energyAvail end
    req.body = spec.body(budget, ctx)
    if req.body then
        req.cost, req.ticks = bodyCost(req.body), spawnTicks(req.body)
        if req.kind == "want" then
            local v = req.value
            if type(v) == "function" then v = v(req.body) end
            local life = lifeOf(req.body) - req.ticks - (req.travel or 0)
            req.score = math.max(0, v or 0) * math.max(0, life) / math.max(1, req.cost)
        end
    else
        req.cost, req.ticks = spec.minCost or 200, 0
    end
end

---Every module's requests, split into due needs (largest loss first), reservations (soonest
---first) and wants (best score first).
local function gatherRequests(c, ctx, energyAvail, energyCap)
    local due, reserved, wants = {}, {}, {}
    local seq = 0
    for mi, m in ipairs(c.modules) do
        for _, r in ipairs((m.requests and m.requests(ctx, energyAvail, energyCap)) or {}) do
            if c.roles[r.role] then
                seq = seq + 1
                r.seq, r.module = seq, mi
                prepare(c, ctx, r, energyAvail, energyCap)
                if r.kind == "need" and (r.from or 0) <= 0 then
                    due[#due + 1] = r
                elseif r.kind == "need" then
                    if r.body then
                        r.startBy = r.from - r.ticks
                        reserved[#reserved + 1] = r
                    end
                elseif r.body then
                    wants[#wants + 1] = r
                end
            end
        end
    end
    table.sort(due, function(a, b)
        if a.loss ~= b.loss then return (a.loss or 0) > (b.loss or 0) end
        return a.seq < b.seq
    end)
    table.sort(reserved, function(a, b)
        if a.startBy ~= b.startBy then return a.startBy < b.startBy end
        return a.seq < b.seq
    end)
    table.sort(wants, function(a, b)
        if a.score ~= b.score then return a.score > b.score end
        return a.seq < b.seq
    end)
    return due, reserved, wants
end

---Whether want may start on a spawn now without making a reserved need late: some other
---spawn is free by the time each reservation must start, or the want is done by then; and the
---energy left after the want covers each reservation in turn at its start, refilling at income
---per tick up to capacity in between, so a room's capacity bounds what it holds at once, not
---what it owes in all.
local function allowed(want, reserved, energy, energyCap, income, freeAt)
    local stock, at = energy - want.cost, 0
    for i, r in ipairs(reserved) do
        local start = math.max(0, r.startBy)
        local others = 0
        for _, t in ipairs(freeAt) do
            if t <= start then others = others + 1 end
        end
        if want.ticks > start and others < i then
            return false, r
        end
        stock = math.min(energyCap, stock + income * (start - at))
        if stock < r.cost then
            return false, r
        end
        stock, at = stock - r.cost, start
    end
    return true
end

---Note the need that holds or takes the spawn, and a want short for longer than starveAfter.
local function logNeeds(c, ctx, top, wantsShort)
    local name, memory = ctx.room.name, screeps.Memory
    Hive.notice(memory, "need:" .. name, top and (top.role .. ":" .. (top.reason or "")) or nil,
        top and string.format("%s: %s needed: %s", name, top.role, top.reason or "?"))
    local since = ctx.memory.wantSince or {}
    ctx.memory.wantSince = since
    local now = (screeps.Game and screeps.Game.time) or 0
    for role in pairs(since) do
        if not wantsShort[role] then since[role] = nil end
    end
    for role in pairs(wantsShort) do
        since[role] = since[role] or now
        local starved = now - since[role] >= (c.starveAfter or 3000)
        Hive.notice(memory, "starve:" .. name .. ":" .. role, starved or nil,
            starved and string.format("WARN: %s: %s wanted for %d ticks", name, role, now - since[role]))
    end
end

---Spawn by needs and wants on every idle spawn in the room, or say why not.
local function spawnScored(c, ctx)
    local room, rmem = ctx.room, ctx.memory
    local energyAvail = room.energyAvailable or 0
    local energyCap = math.max(energyAvail, room.energyCapacityAvailable or energyAvail)
    refreshRoster(c, ctx, energyCap)
    rmem.nextSpawnHave, rmem.nextSpawnNeed = nil, nil

    local spawns = c.spawns(room)
    if #spawns == 0 then
        rmem.nextSpawn = "no spawn"
        return
    end
    local idle, freeAt = {}, {}
    for _, s in ipairs(spawns) do
        if s.spawning then
            freeAt[#freeAt + 1] = (type(s.spawning) == "table" and s.spawning.remainingTime) or 0
        else
            idle[#idle + 1] = s
        end
    end

    local due, reserved, wants = gatherRequests(c, ctx, energyAvail, energyCap)
    local wantsShort = {}
    for _, w in ipairs(wants) do wantsShort[w.role] = true end
    logNeeds(c, ctx, due[1], wantsShort)

    if #idle == 0 then
        local s = spawns[1].spawning
        local sname = (type(s) == "table" and s.name) or nil
        rmem.nextSpawn = sname and ("spawning " .. tostring(sname)) or "spawning"
        local need = type(s) == "table" and s.needTime
        if need and need > 0 then
            rmem.nextSpawnHave, rmem.nextSpawnNeed = need - (s.remainingTime or 0), need
        end
        return
    end

    local energy, income = energyAvail, ctx.facts.income or 0
    local status, spawned = nil, 0
    local di, taken = 1, {}
    for si, spawn in ipairs(idle) do
        -- Spawns after this one that are idle now count as free for the reservations.
        local others = {}
        for _, t in ipairs(freeAt) do others[#others + 1] = t end
        for j = si + 1, #idle do others[#others + 1] = 0 end
        local pick = nil
        local need = due[di]
        if need then
            if not need.body or need.cost > energy then
                status = "saving for " .. need.role .. " (need: " .. (need.reason or "?") .. ")"
                rmem.nextSpawnHave, rmem.nextSpawnNeed = energy, need.cost
                break
            end
            pick, di = need, di + 1
        else
            local held = nil
            for _, w in ipairs(wants) do
                if not taken[w] then
                    local ok, by = allowed(w, reserved, energy, energyCap, income, others)
                    if ok then
                        pick = w
                        break
                    end
                    held = held or by
                end
            end
            if pick and pick.cost > energy then
                status = "saving for " .. pick.role
                rmem.nextSpawnHave, rmem.nextSpawnNeed = energy, pick.cost
                break
            end
            if not pick then
                if held then
                    status = "holding for " .. held.role .. " (" .. (held.reason or "?") .. ")"
                end
                break
            end
        end
        taken[pick] = true
        local res = spawnOne(c, ctx, spawn, pick, pick.body, spawned > 0 and ("_" .. spawned) or "")
        if res == screeps.OK then
            energy = energy - pick.cost
            spawned = spawned + 1
            status = status or ("spawning " .. pick.role)
        else
            status = status or ("waiting to spawn " .. pick.role)
            break
        end
    end
    rmem.nextSpawn = status or LOOKAHEAD_IDLE
end

---One owned room's tick: every module's sense, the spawn, then every module's run and report.
local function runRoom(c, ctx)
    for _, m in ipairs(c.modules) do
        if m.sense then m.sense(ctx) end
    end
    if c.arbiter == "scoring" then
        spawnScored(c, ctx)
    else
        spawnNext(c, ctx)
    end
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
    check(spec)
    local c = setmetatable({}, { __index = spec })
    c.roles, c.order = rolesOf(spec.modules)
    c.bucketSave = spec.bucketSave or -math.huge
    c.bucketCritical = spec.bucketCritical or -math.huge
    c.isOwned = spec.isOwned or owned
    c.spawns = spec.spawns or function(room)
        local s = c.primarySpawn(room)
        return s and { s } or {}
    end
    local deferred = {}
    for _, role in ipairs(c.order) do
        if c.roles[role].deferrable then deferred[#deferred + 1] = role end
    end
    table.sort(deferred)
    c.deferred = table.concat(deferred, ", ")
    local function loop(game, memory)
        cleanupMemory(game, memory)
        adopt(game, c.modules, c.defaultRole, c.adoptUnknown and c.roles or nil)
        local byHome, ttls = countByHome(game, c.roles, c.order, c.defaultRole, c.homeOf)
        local colonies = {}
        for _, room in pairs(game.rooms or {}) do
            if c.everyRoom then c.everyRoom(room) end
            if c.isOwned(room) then
                local ctx = c.newRoom(room)
                ctx.counts = byHome[room.name] or zeroCounts(c.order)
                ctx.ttls = ttls[room.name] or {}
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
