-- labs.lua: a colony's reactions. The colony keeps a stock of the compounds its boosts use
-- (Labs.TARGETS). When one runs short, Labs.choose works back through REACTIONS to a reaction
-- whose reagents the colony holds, making intermediates first: GH needs ghodium, which needs
-- ZK and UL. A batch is one product and an amount. The hub creep (hub.lua) loads the two
-- input labs with its reagents and empties the output labs (Labs.hubJob), and Labs.run runs
-- every output lab it can. Trade (trade.lua) keeps BASE_STOCK of every base mineral, as much
-- as a batch uses.
--
-- Boosts: a hauler or upgrader spawned while its compound is in stock carries memory.boost
-- (Labs.pickBoost) and goes to the boost lab, the last output lab, before its work
-- (Labs.boostCreep). While one waits, the hub loads that lab with the compound and energy
-- first and it reacts nothing.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local hubLoad <const> = require("hub_load")

local Labs = {}

-- Compounds kept in stock, the first short one made first: KH for haulers' CARRY, then the
-- upgraders' GH line up to XGH2O.
Labs.TARGETS = {
    { res = "KH", want = 1000 },
    { res = "XGH2O", want = 3000 },
    { res = "GH2O", want = 1000 },
    { res = "GH", want = 1000 },
}
-- The most a batch makes, and the least worth starting.
Labs.BATCH = 1000
Labs.BATCH_MIN = 100
-- Product an output lab holds before the hub empties it, unless the batch is over.
Labs.OUTPUT_EMPTY = 500

-- Each role's boosted part and its compounds, best first.
Labs.BOOSTS = {
    hauler = { part = "carry", res = { "KH" } },
    upgrader = { part = "work", res = { "XGH2O", "GH2O", "GH" } },
}
-- A creep with fewer ticks than this to live works unboosted: the boost no longer pays for
-- the trip.
Labs.BOOST_TTL = 1200

local BASE <const> = { H = true, O = true, U = true, L = true, K = true, Z = true, X = true }

local recipes ---@type table<string, string[]>|nil

---The two reagents of product, from REACTIONS, or nil for a base mineral.
---@param product string
---@return string[]|nil
function Labs.recipe(product)
    if not recipes then
        recipes = {}
        for a, row in pairs(screeps.REACTIONS or {}) do
            for b, p in pairs(row) do
                if not recipes[p] or a < recipes[p][1] then
                    recipes[p] = a < b and { a, b } or { b, a }
                end
            end
        end
    end
    return recipes[product]
end

---What the colony holds of each resource in its storage, terminal and labs and on its hub
---(hub_load.lua).
---@param room Room
---@param labs StructureLab[]
---@return table<string, integer>
function Labs.holdings(room, labs)
    local held = {}
    local function add(store)
        for res, n in pairs(store or {}) do
            held[res] = (held[res] or 0) + n
        end
    end
    if room.storage then add(room.storage.store) end
    if room.terminal then add(room.terminal.store) end
    add(hubLoad(room))
    for _, lab in ipairs(labs) do
        if lab.mineralType then
            held[lab.mineralType] = (held[lab.mineralType] or 0) + lab.store[lab.mineralType]
        end
    end
    return held
end

---The reaction to make toward product: product itself when the colony holds both reagents,
---else the first short reagent's own reaction, depth first; nil when only base minerals are
---missing.
---@param product string
---@param held table<string, integer>
---@param depth? integer
---@return string|nil
function Labs.step(product, held, depth)
    depth = depth or 0
    local recipe = Labs.recipe(product)
    if not recipe or depth > 6 then
        return nil
    end
    local ready = true
    for _, r in ipairs(recipe) do
        if (held[r] or 0) < Labs.BATCH_MIN then
            ready = false
        end
    end
    if ready then
        return product
    end
    for _, r in ipairs(recipe) do
        if (held[r] or 0) < Labs.BATCH_MIN and not BASE[r] then
            local sub = Labs.step(r, held, depth + 1)
            if sub then
                return sub
            end
        end
    end
    return nil
end

---The next batch for the colony: the reaction toward the first target it holds too little of.
---Its rank is that target's place in Labs.TARGETS.
---@param held table<string, integer>
---@return {product: string, a: string, b: string, left: integer, rank: integer}|nil
function Labs.choose(held)
    for rank, t in ipairs(Labs.TARGETS) do
        if (held[t.res] or 0) < t.want then
            local product = Labs.step(t.res, held)
            if product then
                local r = Labs.recipe(product) --[[@as string[] ]]
                local amount = math.min(Labs.BATCH, held[r[1]] or 0, held[r[2]] or 0)
                local reaction = screeps.LAB.REACTION_AMOUNT
                amount = amount - amount % reaction
                if amount >= Labs.BATCH_MIN then
                    return { product = product, a = r[1], b = r[2], left = amount, rank = rank }
                end
            end
        end
    end
    return nil
end

local rolesCache = {} ---@type table<string, table>

---The two input tiles of the planner's lab stamp (plan.labs, packed "x,y;x,y;..."), or nil.
---@param rmem table|nil
---@return integer[]|nil
local function stampInputs(rmem)
    local packed = rmem and type(rmem.plan) == "table" and rmem.plan.labs
    if type(packed) ~= "string" then
        return nil
    end
    local x1, y1, x2, y2 = string.match(packed, "^(%d+),(%d+);(%d+),(%d+)")
    if not x1 then
        return nil
    end
    return { tonumber(x1), tonumber(y1), tonumber(x2), tonumber(y2) }
end

---The room's active labs, and which two are the inputs: the planner's stamp inputs
---(lab_stamp.lua) when both stand, else the pair with the most other labs within range 2 of
---both. The outputs are the other labs within range 2 of both inputs. Worked out once a tick.
---@param room Room
---@param rmem? table the room's memory, holding the planner's plan
---@return StructureLab|nil in1, StructureLab|nil in2, StructureLab[] outputs, StructureLab[] all
function Labs.roles(room, rmem)
    local now = screeps.Game.time or 0
    local c = rolesCache[room.name]
    if c and c.time == now then
        return c.in1, c.in2, c.outputs, c.all
    end
    local labs, xs, ys = {}, {}, {} ---@type StructureLab[], integer[], integer[]
    for _, s in ipairs(scanRoom(room, screeps.FIND.MY_STRUCTURES)) do
        if s.structureType == screeps.STRUCTURE.LAB and s:isActive() then
            labs[#labs + 1] = s --[[@as StructureLab]]
        end
    end
    table.sort(labs, function(p, q)
        if p.pos.y ~= q.pos.y then return p.pos.y < q.pos.y end
        return p.pos.x < q.pos.x
    end)
    for i, lab in ipairs(labs) do
        xs[i], ys[i] = lab.pos.x, lab.pos.y
    end
    local function near(i, j)
        return math.max(math.abs(xs[i] - xs[j]), math.abs(ys[i] - ys[j])) <= 2
    end
    local best, bi, bj = 0, nil, nil
    local stamp = stampInputs(rmem)
    if stamp then
        for i = 1, #labs do
            if xs[i] == stamp[1] and ys[i] == stamp[2] then
                bi = i
            elseif xs[i] == stamp[3] and ys[i] == stamp[4] then
                bj = i
            end
        end
        if bi and bj then
            best = math.maxinteger
        else
            bi, bj = nil, nil
        end
    end
    for i = 1, #labs do
        for j = i + 1, #labs do
            local n = 0
            for k = 1, #labs do
                if k ~= i and k ~= j and near(k, i) and near(k, j) then
                    n = n + 1
                end
            end
            if n > best then
                best, bi, bj = n, i, j
            end
        end
    end
    local outputs = {}
    if bi then
        for k = 1, #labs do
            if k ~= bi and k ~= bj and near(k, bi) and near(k, bj) then
                outputs[#outputs + 1] = labs[k]
            end
        end
    end
    c = { time = now, in1 = bi and labs[bi], in2 = bj and labs[bj], outputs = outputs, all = labs }
    rolesCache[room.name] = c
    return c.in1, c.in2, c.outputs, c.all
end

---The unboosted parts of creep that boost would boost.
---@param body BodyPart[]|BodyPartType[]
---@param part string
---@return integer
local function boostable(body, part)
    local n = 0
    for _, p in ipairs(body) do
        if (type(p) == "table" and p.type == part and not p.boost) or p == part then
            n = n + 1
        end
    end
    return n
end

---The compound a role's new creep with body should be boosted with: the best one the room's
---storage and terminal hold enough of for every part, with labs to boost from; else nil.
---@param room Room
---@param role string
---@param body BodyPartType[]
---@return string|nil
function Labs.pickBoost(room, role, body)
    local b = Labs.BOOSTS[role]
    if not b or not room.controller or room.controller.level < 6 then
        return nil
    end
    local _, _, outputs = Labs.roles(room, screeps.Memory.rooms and screeps.Memory.rooms[room.name])
    local n = boostable(body, b.part)
    if #outputs == 0 or n == 0 then
        return nil
    end
    local held = Labs.holdings(room, {})
    for _, res in ipairs(b.res) do
        if (held[res] or 0) >= n * screeps.LAB.BOOST_MINERAL then
            return res
        end
    end
    return nil
end

local wantCache = {} ---@type table<string, table>

---The boost the room's labs are wanted for: the first creep (by name) waiting at home for one,
---as {res, parts}; nil when none waits. Worked out once a tick.
---@param room Room
---@return {res: string, parts: integer}|nil
function Labs.boostWant(room)
    local now = screeps.Game.time or 0
    local c = wantCache[room.name]
    if c and c.time == now then
        return c.want
    end
    local want, first = nil, nil
    for _, creep in ipairs(scanRoom(room, screeps.FIND.MY_CREEPS)) do
        local m = creep.memory
        local b = m and m.boost and Labs.BOOSTS[m.role]
        if b and m.room == room.name and (first == nil or creep.name < first) then
            local n = boostable(creep.body, b.part)
            if n > 0 then
                want, first = { res = m.boost, parts = n }, creep.name
            end
        end
    end
    wantCache[room.name] = { time = now, want = want }
    return want
end

---The boost lab: the last output lab, or nil.
---@param outputs StructureLab[]
---@return StructureLab|nil
local function boostLabOf(outputs)
    return outputs[#outputs]
end

---One tick of a creep that wants a boost (memory.boost): go to the boost lab and be boosted
---once it holds enough. Returns true while that takes the creep's tick; false once it is
---boosted or there is nothing to wait for, having cleared memory.boost.
---@param creep Creep
---@return boolean
function Labs.boostCreep(creep)
    local m = creep.memory
    local b = m.boost and Labs.BOOSTS[m.role]
    if not b then
        m.boost = nil
        return false
    end
    local room = creep.room
    local rooms = screeps.Memory.rooms
    local _, _, outputs = Labs.roles(room, rooms and rooms[room.name])
    local lab = boostLabOf(outputs)
    local n = boostable(creep.body, b.part)
    if not lab or n == 0 or (creep.ticksToLive or 0) < Labs.BOOST_TTL or room.name ~= m.room then
        m.boost = nil
        return false
    end
    if not creep.pos:isNearTo(lab) then
        creep:moveTo(lab, { range = 1 })
        return true
    end
    -- memory.boost stays until the parts show boosted: the hub keeps the lab loaded for as long
    -- as a creep wants it, and the boost lands only after this tick's intents.
    if lab.mineralType == m.boost and lab.store[m.boost] >= n * screeps.LAB.BOOST_MINERAL
        and lab.store.energy >= n * screeps.LAB.BOOST_ENERGY then
        lab:boostCreep(creep)
    end
    return true
end

---The hub's job for the boost lab while a creep waits: empty another mineral, then bring the
---compound, then energy, each for every part; nil when the lab is ready or nothing waits.
---@param room Room
---@param lab StructureLab
---@param want {res: string, parts: integer}
---@param store Structure
---@param capacity integer
---@return {from: Structure, to: Structure, res: string, amount: integer}|nil
local function boostJob(room, lab, want, store, capacity)
    local m = lab.mineralType
    if m and m ~= want.res then
        return { from = lab, to = store, res = m, amount = math.min(capacity, lab.store[m]) }
    end
    local needs = {
        { res = want.res, n = want.parts * screeps.LAB.BOOST_MINERAL - (lab.store[want.res] or 0) },
        { res = "energy", n = want.parts * screeps.LAB.BOOST_ENERGY - lab.store.energy },
    }
    for _, need in ipairs(needs) do
        if need.n > 0 then
            for _, src in ipairs({ room.terminal, room.storage }) do
                local have = src and src.store[need.res] or 0
                if have > 0 then
                    return { from = src, to = lab, res = need.res, amount = math.min(capacity, need.n, have) }
                end
            end
        end
    end
    return nil
end

---Keep room's batch (rmem.lab) going: start the next one when the last is done, and run
---every output lab that can react.
---@param room Room
---@param rmem table
function Labs.run(room, rmem)
    local in1, in2, outputs, all = Labs.roles(room, rmem)
    if not in1 or not in2 or #outputs == 0 then
        rmem.lab = nil
        return
    end
    local held = Labs.holdings(room, all)
    local batch = rmem.lab
    if batch and (batch.left <= 0 or (held[batch.a] or 0) < screeps.LAB.REACTION_AMOUNT
            or (held[batch.b] or 0) < screeps.LAB.REACTION_AMOUNT) then
        batch = nil
    end
    -- A batch toward an earlier target takes over: with one output lab a batch takes thousands
    -- of ticks, and the reagents for KH may arrive while an intermediate is reacting.
    local fresh = Labs.choose(held)
    if not batch or (fresh and fresh.rank < (batch.rank or math.maxinteger)) then
        batch = fresh
        rmem.lab = batch
    end
    if not batch or in1.mineralType ~= batch.a or in2.mineralType ~= batch.b then
        return
    end
    local per = screeps.LAB.REACTION_AMOUNT
    local reserved = Labs.boostWant(room) and boostLabOf(outputs)
    for _, out in ipairs(outputs) do
        if out == reserved then
            break
        end
        if batch.left <= 0 or in1.store[batch.a] < per or in2.store[batch.b] < per then
            break
        end
        if out.cooldown == 0 and (out.mineralType == nil or out.mineralType == batch.product)
            and out.store:getFreeCapacity(batch.product) >= per
            and out:runReaction(in1, in2) == screeps.OK then
            batch.left = batch.left - per
        end
    end
end

---The hub's next lab job: {from, to, res, amount}, moving from a store to a lab or back, or nil.
---Clearing comes first (an input lab holding the wrong reagent, an output lab holding
---something other than the product, or product enough to empty), then loading the inputs.
---@param room Room
---@param rmem table
---@param capacity integer
---@return {from: Structure, to: Structure, res: string, amount: integer}|nil
function Labs.hubJob(room, rmem, capacity)
    local store = room.terminal or room.storage
    if not store then
        return nil
    end
    local in1, in2, outputs = Labs.roles(room, rmem)
    if not in1 or not in2 then
        return nil
    end
    local want = Labs.boostWant(room)
    local boostLab = want and boostLabOf(outputs)
    if boostLab then
        local job = boostJob(room, boostLab, want --[[@as table]], store, capacity)
        if job then
            return job
        end
    end
    local batch = rmem.lab
    local inputs = { { lab = in1, res = batch and batch.a }, { lab = in2, res = batch and batch.b } }
    for _, i in ipairs(inputs) do
        local m = i.lab.mineralType
        if m and m ~= i.res then
            return { from = i.lab, to = store, res = m, amount = math.min(capacity, i.lab.store[m]) }
        end
    end
    for _, out in ipairs(outputs) do
        local m = out ~= boostLab and out.mineralType
        if m and (not batch or m ~= batch.product or out.store[m] >= Labs.OUTPUT_EMPTY) then
            return { from = out, to = store, res = m, amount = math.min(capacity, out.store[m]) }
        end
    end
    if not batch then
        return nil
    end
    for _, i in ipairs(inputs) do
        local have = i.lab.store[i.res] or 0
        local need = math.min(batch.left, i.lab.store:getCapacity(i.res) or 0) - have
        if need >= screeps.LAB.REACTION_AMOUNT then
            for _, src in ipairs({ room.terminal, room.storage }) do
                local n = src and src.store[i.res] or 0
                if n > 0 then
                    return { from = src, to = i.lab, res = i.res, amount = math.min(capacity, need, n) }
                end
            end
        end
    end
    return nil
end

return Labs
