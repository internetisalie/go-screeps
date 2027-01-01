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
---@field highwayTTL? integer     -- powerbanks: how long a highway room may go unseen, while the colony goes after banks
---@field scoutNeighbours? boolean -- remotes: keep the neighbours' intel fresh, for choosing the remote rooms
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
---@field orders? fun(c: RoomContext, energyCap: integer, fresh: boolean) -- sets the rooms the plan across rooms gives the colony (Strategic.set); fresh: choose anew, else keep one that serves
---@field goals? fun(c: RoomContext, energyCap: integer): GoalProposal[]|nil -- the goals it would have the colony hold until the next review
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
---@field first? boolean             -- takes its turn before the others when CPU is short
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
---@field roster? fun(memory: table, room: string, urgent: boolean, work: fun()) -- how often goals are reviewed and wants run
---@field everyRoom? fun(room: Room)   -- for each visible room, owned or not
---@field isOwned? fun(room: Room): boolean -- whether the bot runs the room; default its controller or a spawn
---@field plan? fun(c: RoomContext): boolean -- background planning slice, done when true
---@field planPeriod? integer          -- default 25
---@field background? fun(memory: Memory, game: Game) -- after planning, when the bucket allows
---@field bucketSave? integer           -- below it, turns are held under the limit and nothing is planned in the background, until it is twice this
---@field bucketCritical? integer       -- below it, deferrable roles skip their turn
---@field afterTick? fun(game: Game, memory: Memory)
---@field namePrefix? string          -- before each new creep's name
---@field homeOf? fun(creep: Creep): string|nil -- the room a creep counts for; default memory.room, else where it is
---@field adoptUnknown? boolean       -- re-adopt a creep whose role no module owns (one another bot spawned)

local screeps = require('screeps')
local Hive = require('hive')
local check = require('compose_check')
local Arbiter = require('arbiter')
local Goals = require('goals')
local Strategic = require('strategic')
local Plans = require('plans')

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

---The order roles take their turns in when CPU is short: those marked first, the rest by priority,
---and the deferrable ones last.
local function shortOrder(roles, order)
    local out = {}
    for rank = 1, 3 do
        for _, role in ipairs(order) do
            local r = roles[role]
            if rank == (r.first and 1 or r.deferrable and 3 or 2) then out[#out + 1] = role end
        end
    end
    return out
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

---Settle the colony's goals: its orders from the plan across rooms, and what every module proposes.
local function reviewGoals(c, ctx, energyCap)
    local proposals = Strategic.goals(ctx.room.name)
    for _, m in ipairs(c.modules) do
        for _, p in ipairs((m.goals and m.goals(ctx, energyCap)) or {}) do
            p.by = p.by or m.name
            proposals[#proposals + 1] = p
        end
    end
    Goals.review(ctx.memory, ctx.room.name, proposals)
end

---Review the colony's goals and refresh its roster from every module's wants, when due.
local function refreshRoster(c, ctx, energyCap)
    local rmem = ctx.memory
    local threat = ctx.facts.threatLevel
    local urgent = rosterStale(rmem.desiredRoles, c.order) or rmem.rosterLevel ~= ctx.rcl
        or rmem.rosterCapacity ~= energyCap or rmem.rosterThreat ~= threat
    local work = function()
        reviewGoals(c, ctx, energyCap)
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

---The room's situation for the arbiter: its roles, creeps, roster, spawns and energy, with the
---modules' requests gathered when the arbiter asks for them.
local function situation(c, ctx, spawns)
    local room = ctx.room
    local energyAvail = room.energyAvailable or 0
    local energyCap = math.max(energyAvail, room.energyCapacityAvailable or energyAvail)
    return {
        roles = c.roles, order = c.order, counts = ctx.counts, desired = ctx.memory.desiredRoles or {},
        spawns = spawns, energy = energyAvail, capacity = energyCap, income = ctx.facts.income or 0, ctx = ctx,
        urgent = function()
            local out = {}
            for _, m in ipairs(c.modules) do
                for _, r in ipairs((m.urgent and m.urgent(ctx, energyAvail, energyCap)) or {}) do out[#out + 1] = r end
            end
            return out
        end,
        requests = function()
            local out = {}
            for _, m in ipairs(c.modules) do
                for _, r in ipairs((m.requests and m.requests(ctx, energyAvail, energyCap)) or {}) do out[#out + 1] = r end
            end
            return out
        end,
    }
end

---Spawn the room's creeps by the composition's arbiter, or say why not, in the room's nextSpawn
---for the viewer.
local function spawnRoom(c, ctx)
    local room, rmem = ctx.room, ctx.memory
    local energyAvail = room.energyAvailable or 0
    refreshRoster(c, ctx, math.max(energyAvail, room.energyCapacityAvailable or energyAvail))
    rmem.nextSpawnHave, rmem.nextSpawnNeed = nil, nil

    local spawns, decide
    if c.arbiter == "scoring" then
        spawns, decide = c.spawns(room), Arbiter.scoring
    else
        spawns, decide = { c.primarySpawn(room) }, Arbiter.fixed
    end
    local d = decide(situation(c, ctx, spawns))
    if d.wantsShort then logNeeds(c, ctx, d.top, d.wantsShort) end

    local status = nil
    for i, p in ipairs(d.picks) do
        local res = spawnOne(c, ctx, spawns[p.spawn], p.req, p.body, i > 1 and ("_" .. (i - 1)) or "")
        if res ~= screeps.OK then
            rmem.nextSpawn = status or ("waiting to spawn " .. p.req.role)
            return
        end
        status = status or ("spawning " .. p.req.role)
    end
    rmem.nextSpawn = d.status or status or Arbiter.IDLE
    if d.status then rmem.nextSpawnHave, rmem.nextSpawnNeed = d.have, d.need end
end

---Every owned room, read by every module's sense.
---@return RoomContext[]
local function senseRooms(c, game)
    local byHome, ttls = countByHome(game, c.roles, c.order, c.defaultRole, c.homeOf)
    local colonies = {}
    for _, room in pairs(game.rooms or {}) do
        if c.everyRoom then c.everyRoom(room) end
        if c.isOwned(room) then
            local ctx = c.newRoom(room)
            ctx.counts = byHome[room.name] or zeroCounts(c.order)
            ctx.ttls = ttls[room.name] or {}
            ctx.facts = ctx.facts or {}
            for _, m in ipairs(c.modules) do
                if m.sense then m.sense(ctx) end
            end
            colonies[#colonies + 1] = ctx
        end
    end
    return colonies
end

---One owned room's tick once it is sensed: the spawn, then every module's run and report.
local function runRoom(c, ctx)
    spawnRoom(c, ctx)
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

-- While the bucket refills, creeps take their turns until this much of the limit is used.
local SHORT <const> = 0.9

-- A bucket below this many ticks of the limit may not pay for one whole turn.
local EMPTY <const> = 3

---Whether the bucket is too empty for a turn. The engine would stop the turn part way and undo its
---Memory changes, and the bot would do the same work again every tick without finishing it.
local function sitOut(c, game)
    local cpu = game.cpu
    return c.bucketCritical > 0 and cpu and cpu.limit and (cpu.bucket or math.huge) < EMPTY * cpu.limit
end

---The bucket policy's state: "critical", "saving" or nil. Saving lasts until the bucket holds twice
---bucketSave, so that a bot at the edge does not change state every few ticks.
local function bucketState(c, memory, bucket)
    if bucket < c.bucketCritical then return "critical" end
    local was = memory.notices and memory.notices.bucket
    if bucket < (was and 2 or 1) * c.bucketSave then return "saving" end
    return nil
end

---Every creep's turn.
local function runCreeps(c, game)
    for _, creep in pairs(game.creeps or {}) do
        local role = creep.memory and creep.memory.role
        local rs = c.roles[role] or c.roles[c.defaultRole]
        if rs then rs.run(creep) end
    end
end

---The creeps' turns while the bucket refills: role by role, those that matter most first, until the
---turn has used its share of the limit. A turn cut off by the engine loses its Memory changes and
---does the same work again the next tick, so the rest stand idle instead. They keep the job they
---have for a later tick, and are counted as plans without CPU. Within a role another creep is
---first each tick, so the same ones do not always wait.
local function runCreepsShort(c, game, critical)
    local byRole = {}
    for name, creep in pairs(game.creeps or {}) do
        local role = creep.memory and creep.memory.role
        if not c.roles[role] then role = c.defaultRole end
        if role then
            local list = byRole[role] or {}
            byRole[role] = list
            list[#list + 1] = { name = name, creep = creep }
        end
    end
    local cpu = game.cpu
    local most = cpu.getUsed and cpu.limit and cpu.limit * SHORT
    for _, role in ipairs(c.shortOrder) do
        local list, rs = byRole[role] or {}, c.roles[role]
        if not (critical and rs.deferrable) then
            table.sort(list, function(a, b) return a.name < b.name end)
            for i = 0, #list - 1 do
                if most and cpu.getUsed() >= most then
                    Plans.made(role, "budget")
                else
                    rs.run(list[((game.time or 0) + i) % #list + 1].creep)
                end
            end
        end
    end
end

---The bucket policy's notice, when its state changes.
local function noticeBucket(c, memory, bucket, state)
    local msg = "CPU bucket recovered: all work resumed"
    if state == "critical" then
        msg = string.format("WARN: CPU bucket %d below %d: %s skip their turns", bucket, c.bucketCritical, c.deferred)
    elseif state == "saving" then
        msg = string.format("WARN: CPU bucket %d below %d: turns held under the CPU limit, background room planning paused", bucket, c.bucketSave)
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
    for _, m in ipairs(spec.modules) do c.strategic = c.strategic or m.orders ~= nil end
    local deferred = {}
    for _, role in ipairs(c.order) do
        if c.roles[role].deferrable then deferred[#deferred + 1] = role end
    end
    table.sort(deferred)
    c.deferred = table.concat(deferred, ", ")
    c.shortOrder = shortOrder(c.roles, c.order)
    local function loop(game, memory)
        if sitOut(c, game) then
            Plans.made("bot", "budget")
            return
        end
        cleanupMemory(game, memory)
        adopt(game, c.modules, c.defaultRole, c.adoptUnknown and c.roles or nil)
        local colonies = senseRooms(c, game)
        if c.strategic then Strategic.review(colonies, c.modules) end
        for _, ctx in ipairs(colonies) do runRoom(c, ctx) end
        local bucket = (game.cpu and game.cpu.bucket) or math.huge
        local state = game.cpu and spec.bucketSave and bucketState(c, memory, bucket)
        if state then runCreepsShort(c, game, state == "critical") else runCreeps(c, game) end
        if not state then
            if c.plan then Hive.maintain(memory, game, colonies, c.plan, c.planPeriod or 25) end
            if c.background then c.background(memory, game) end
        end
        if game.cpu and spec.bucketSave then noticeBucket(c, memory, bucket, state or nil) end
        if c.afterTick then c.afterTick(game, memory) end
    end
    return { loop = loop, roles = c.roles }
end

return Compose
