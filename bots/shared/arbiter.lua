-- The arbiters (docs/strategy.md): which creeps a room spawns this tick, decided from the
-- room's situation alone. They spawn nothing and write no memory: compose.lua gathers the
-- situation, spawns what the decision picks and keeps its status for the viewer.
--
-- fixed walks the roles in priority order and spawns the first short of the room's roster,
-- unless a module's urgent request comes first. scoring spawns needs before wants: a need is due
-- when its `from` is 0 or less, and due needs go by loss, largest first. A need still to come is
-- a reservation: no want may take the spawn time or energy it will need. Wants go by value over
-- the life the creep has left after spawning and travel, per energy.

---@class ArbiterSpawn
---@field spawning? boolean|{name?: string, needTime?: integer, remainingTime?: integer}

---@class ArbiterSituation
---@field roles table<string, StrategyRole>
---@field order string[]                  -- the roles by priority, then name
---@field counts table<string, integer>   -- the room's creeps by role
---@field desired table<string, integer>  -- fixed: the room's roster
---@field urgent fun(): UrgentRequest[]   -- fixed: asked for only when a spawn is idle
---@field requests fun(): SpawnRequest[]  -- scoring: asked for once a spawn is there
---@field spawns ArbiterSpawn[]           -- the spawns it may use, primary first
---@field energy integer                  -- energy available now
---@field capacity integer                -- what the room holds at most
---@field income number                   -- scoring: energy a tick refilling it
---@field ctx? RoomContext                -- passed to the roles' bodies

---@class ArbiterPick
---@field spawn integer      -- index in situation.spawns
---@field req table          -- the request: role and memory at least
---@field body BodyPartType[]

---@class ArbiterDecision
---@field picks ArbiterPick[]             -- in order; spawn each, stopping at the first refused
---@field status? string                  -- why it spawns no more; nil: "spawning" the first pick, or idle
---@field have? integer                   -- progress toward status's goal, for the viewer
---@field need? integer
---@field top? SpawnRequest               -- scoring: the due need that holds or takes the spawn
---@field wantsShort? table<string, boolean> -- scoring: roles with a want this tick

local screeps = require('screeps')

local Arbiter = {}

Arbiter.IDLE = "idle (economy full)"

local function bodyCost(body)
    local total = 0
    for _, part in ipairs(body) do
        total = total + (screeps.COST[part] or 0)
    end
    return total
end
Arbiter.bodyCost = bodyCost

---The decision while every usable spawn is busy: spawning s's creep, with its progress.
local function busy(s)
    local sname = (type(s) == "table" and s.name) or nil
    local d = { picks = {}, status = sname and ("spawning " .. tostring(sname)) or "spawning" }
    local need = type(s) == "table" and s.needTime
    if need and need > 0 then
        d.have, d.need = need - (s.remainingTime or 0), need
    end
    return d
end

---The room's next request by the fixed order: the most urgent request, else the first role
---short of its roster.
local function nextRequest(s)
    local best = nil
    for _, r in ipairs(s.urgent()) do
        if not best or r.priority < best.priority then best = r end
    end
    for _, role in ipairs(s.order) do
        local spec = s.roles[role]
        if best and best.priority <= spec.priority then break end
        if (s.counts[role] or 0) < (s.desired[role] or 0) then
            return { role = role, priority = spec.priority }
        end
    end
    return best
end

---The fixed arbiter: one creep at most, on the primary spawn.
---@param s ArbiterSituation
---@return ArbiterDecision
function Arbiter.fixed(s)
    local spawn = s.spawns[1]
    if not spawn then return { picks = {}, status = "no spawn" } end
    if spawn.spawning then return busy(spawn.spawning) end
    local req = nextRequest(s)
    if not req then return { picks = {}, status = Arbiter.IDLE } end
    local role, spec = req.role, s.roles[req.role]
    local budget = req.budget or s.capacity
    if budget == "available" then budget = s.energy end
    local body = spec.body(budget, s.ctx)
    if not body then
        return { picks = {}, status = "saving for " .. role, have = s.energy, need = spec.minCost or 200 }
    end
    local cost = bodyCost(body)
    if s.energy < cost then
        return { picks = {}, status = "saving for " .. role, have = s.energy, need = cost }
    end
    return { picks = { { spawn = 1, req = req, body = body } } }
end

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
local function prepare(s, req)
    local spec = s.roles[req.role]
    local budget = req.budget or s.capacity
    if budget == "available" then budget = s.energy end
    req.body = spec.body(budget, s.ctx)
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

---The requests for roles of the composition, split into due needs (largest loss first),
---reservations (soonest first) and wants (best score first).
local function sortRequests(s)
    local due, reserved, wants = {}, {}, {}
    local seq = 0
    for _, r in ipairs(s.requests()) do
        if s.roles[r.role] then
            seq = seq + 1
            r.seq = seq
            prepare(s, r)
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
Arbiter.allowed = allowed

---The scoring arbiter: needs and wants on every idle spawn.
---@param s ArbiterSituation
---@return ArbiterDecision
function Arbiter.scoring(s)
    if #s.spawns == 0 then return { picks = {}, status = "no spawn" } end
    local idle, freeAt = {}, {}
    for i, sp in ipairs(s.spawns) do
        if sp.spawning then
            freeAt[#freeAt + 1] = (type(sp.spawning) == "table" and sp.spawning.remainingTime) or 0
        else
            idle[#idle + 1] = i
        end
    end

    local due, reserved, wants = sortRequests(s)
    local wantsShort = {}
    for _, w in ipairs(wants) do wantsShort[w.role] = true end

    local d
    if #idle == 0 then
        d = busy(s.spawns[1].spawning)
    else
        d = { picks = {} }
        local energy = s.energy
        local di, taken = 1, {}
        for ii, si in ipairs(idle) do
            -- Spawns after this one that are idle now count as free for the reservations.
            local others = {}
            for _, t in ipairs(freeAt) do others[#others + 1] = t end
            for _ = ii + 1, #idle do others[#others + 1] = 0 end
            local pick = nil
            local need = due[di]
            if need then
                if not need.body or need.cost > energy then
                    d.status = "saving for " .. need.role .. " (need: " .. (need.reason or "?") .. ")"
                    d.have, d.need = energy, need.cost
                    break
                end
                pick, di = need, di + 1
            else
                local held = nil
                for _, w in ipairs(wants) do
                    if not taken[w] then
                        local ok, by = allowed(w, reserved, energy, s.capacity, s.income, others)
                        if ok then
                            pick = w
                            break
                        end
                        held = held or by
                    end
                end
                if pick and pick.cost > energy then
                    d.status = "saving for " .. pick.role
                    d.have, d.need = energy, pick.cost
                    break
                end
                if not pick then
                    if held then
                        d.status = "holding for " .. held.role .. " (" .. (held.reason or "?") .. ")"
                    end
                    break
                end
            end
            taken[pick] = true
            d.picks[#d.picks + 1] = { spawn = si, req = pick, body = pick.body }
            energy = energy - pick.cost
        end
    end
    d.top, d.wantsShort = due[1], wantsShort
    return d
end

return Arbiter
