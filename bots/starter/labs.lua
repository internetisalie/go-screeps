-- labs.lua: a colony's reactions. The colony keeps a stock of the compounds its boosts use
-- (Labs.TARGETS). When one runs short, Labs.choose works back through REACTIONS to a reaction
-- whose reagents the colony holds, making intermediates first: GH needs ghodium, which needs
-- ZK and UL. A batch is one product and an amount. The hub creep (hub.lua) loads the two
-- input labs with its reagents and empties the output labs (Labs.hubJob), and Labs.run runs
-- every output lab it can. Trade (trade.lua) keeps BASE_STOCK of every base mineral, as much
-- as a batch uses.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")

local Labs = {}

-- Compounds kept in stock, the first short one made first: KH for haulers' CARRY, then the
-- upgraders' GH line up to XGH2O.
Labs.TARGETS = {
    { res = "KH", want = 3000 },
    { res = "XGH2O", want = 3000 },
    { res = "GH2O", want = 1000 },
    { res = "GH", want = 1000 },
}
-- The most a batch makes, and the least worth starting.
Labs.BATCH = 1000
Labs.BATCH_MIN = 100
-- Product an output lab holds before the hub empties it, unless the batch is over.
Labs.OUTPUT_EMPTY = 500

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

---What the colony holds of each resource in its storage, terminal and labs.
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
---@param held table<string, integer>
---@return {product: string, a: string, b: string, left: integer}|nil
function Labs.choose(held)
    for _, t in ipairs(Labs.TARGETS) do
        if (held[t.res] or 0) < t.want then
            local product = Labs.step(t.res, held)
            if product then
                local r = Labs.recipe(product) --[[@as string[] ]]
                local amount = math.min(Labs.BATCH, held[r[1]] or 0, held[r[2]] or 0)
                local reaction = screeps.LAB.REACTION_AMOUNT
                amount = amount - amount % reaction
                if amount >= Labs.BATCH_MIN then
                    return { product = product, a = r[1], b = r[2], left = amount }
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
    if not batch then
        batch = Labs.choose(held)
        rmem.lab = batch
    end
    if not batch or in1.mineralType ~= batch.a or in2.mineralType ~= batch.b then
        return
    end
    local per = screeps.LAB.REACTION_AMOUNT
    for _, out in ipairs(outputs) do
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
    local batch = rmem.lab
    local inputs = { { lab = in1, res = batch and batch.a }, { lab = in2, res = batch and batch.b } }
    for _, i in ipairs(inputs) do
        local m = i.lab.mineralType
        if m and m ~= i.res then
            return { from = i.lab, to = store, res = m, amount = math.min(capacity, i.lab.store[m]) }
        end
    end
    for _, out in ipairs(outputs) do
        local m = out.mineralType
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
