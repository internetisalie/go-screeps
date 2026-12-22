-- defense.lua: Object-oriented room threat tracking, tower focus-fire, Safe Mode, and combat body builders.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")

---@class ThreatState
---@field level integer 0=none or harmless, 1=weak (<=60), 2=normal (<=200), 3=strong (>200)
---@field count integer
---@field strength integer
---@field lastSeen integer

---@class DefenseManager
---@field room Room
---@field threatLevel integer
---@field enemyStrength integer
---@field hostiles Creep[]
local DefenseManager = {}
DefenseManager.__index = DefenseManager

local HEAL_POWER <const> = 12
local ATTACK_POWER <const> = 30
local RANGED_ATTACK_POWER <const> = 10
local TOWER_MIN_DAMAGE <const> = 150 -- TOWER_POWER_ATTACK at TOWER_FALLOFF_RANGE and beyond
DefenseManager.TOWER_MIN_DAMAGE = TOWER_MIN_DAMAGE

---@type table<BodyPartType, integer>
local PART_STRENGTH <const> = {
    attack = 30,
    ranged_attack = 10,
    heal = 12,
    work = 50,
    claim = 15,
}

---@param store? Store
---@return integer
function DefenseManager.getUsedEnergy(store)
    if not store then
        return 0
    end
    return store:getUsedCapacity(screeps.RESOURCE.ENERGY) or 0
end

---@param roomName string
---@return table<string, any>|nil
function DefenseManager.ensureRoomMemory(roomName)
    if not screeps.Memory then
        return nil
    end
    if not screeps.Memory.rooms then
        screeps.Memory.rooms = {}
    end
    if not screeps.Memory.rooms[roomName] then
        screeps.Memory.rooms[roomName] = {}
    end
    return screeps.Memory.rooms[roomName]
end

---Compute Hivemind-style part-weighted combat strength for a hostile creep.
---@param creep Creep
---@return integer
function DefenseManager.scoreHostileCreep(creep)
    if not creep or not creep.body then
        return 0
    end
    local score = 0
    for _, part in ipairs(creep.body) do
        local ptype = part ---@type BodyPartType|BodyPart
        local active = true
        if type(part) == "table" then
            ptype = part.type
            if part.hits ~= nil and part.hits <= 0 then
                active = false
            end
        end
        if active and ptype then
            local w = PART_STRENGTH[ptype]
            if w then
                score = score + w
            end
        end
    end
    return score
end

---Pick a single focus-fire target (lowest HP, tie-broken by closeness to anchor).
---@param hostiles Creep[]
---@param anchorPos? RoomPosition
---@return Creep|nil
function DefenseManager.selectFocusHostile(hostiles, anchorPos)
    local best = nil
    local bestScore = math.maxinteger

    for _, h in ipairs(hostiles) do
        local hp = h.hits or 100
        local dist = 0
        if anchorPos and h.pos then
            dist = anchorPos:getRangeTo(h) or 0
        end
        local score = hp + dist * 25
        if score < bestScore then
            bestScore = score
            best = h
        end
    end

    return best
end

---Select the most critical structure for tower repair.
---@return Structure|nil
function DefenseManager:scanTowerRepairTarget()
    local structures = structuresOf.damaged(self.room)
    if not structures or #structures == 0 then
        return nil
    end

    local criticalRampart = nil
    local lowestRampartHits = 15000
    local worstRegular = nil
    local worstRegularRatio = 0.8

    for _, s in ipairs(structures) do
        if s.hits and s.hitsMax and s.hitsMax > 0 then
            if s.structureType == screeps.STRUCTURE.RAMPART then
                if s.hits < lowestRampartHits and s.hits < s.hitsMax then
                    lowestRampartHits = s.hits
                    criticalRampart = s
                end
            elseif s.structureType ~= screeps.STRUCTURE.WALL then
                local ratio = s.hits / s.hitsMax
                if ratio < worstRegularRatio then
                    worstRegularRatio = ratio
                    worstRegular = s
                end
            end
        end
    end

    if criticalRampart and criticalRampart.hits < 5000 then
        return criticalRampart
    end
    if worstRegular and worstRegular.hits < worstRegular.hitsMax * 0.5 then
        return worstRegular
    end
    if criticalRampart then
        return criticalRampart
    end
    return worstRegular
end

-- Scanning every structure is the expensive part of tower work. Keep the
-- chosen target's id in room memory and rescan only every REPAIR_RESCAN
-- ticks, or sooner once the target is repaired or gone.
local REPAIR_RESCAN <const> = 10

---@return Structure|nil
function DefenseManager:selectTowerRepairTarget()
    local mem = DefenseManager.ensureRoomMemory(self.room.name)
    if not mem then
        return self:scanTowerRepairTarget()
    end
    local now = screeps.Game.time or 0
    if now < (mem.towerRepairScan or 0) then
        if not mem.towerRepair then
            return nil
        end
        local target = screeps.Game.getObjectById(mem.towerRepair) --[[@as Structure|nil]]
        if target and target.hits and target.hitsMax and target.hits < target.hitsMax then
            return target
        end
    end
    local target = self:scanTowerRepairTarget()
    mem.towerRepair = target and target.id or nil
    mem.towerRepairScan = now + REPAIR_RESCAN
    return target
end

---Construct a DefenseManager bound to a specific owned Room.
---@param room Room
---@return DefenseManager
function DefenseManager.new(room)
    return setmetatable({
        room = room,
        threatLevel = 0,
        enemyStrength = 0,
        hostiles = {},
    }, DefenseManager)
end

---Assess hostile presence and record threat state in Memory.rooms[room.name].
---@return integer threatLevel
---@return Creep[] hostiles
function DefenseManager:assessThreat()
    local room = self.room
    local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
    local count = #hostiles
    local enemyStrength = 0
    local level = 0

    if count > 0 then
        for _, c in ipairs(hostiles) do
            enemyStrength = enemyStrength + DefenseManager.scoreHostileCreep(c)
        end
        -- A creep that can neither attack, heal, dismantle nor claim (a scout, an empty hauler)
        -- is no threat: it would draw defenders and hold back the room's raids and growth.
        if enemyStrength > 200 then
            level = 3
        elseif enemyStrength > 60 then
            level = 2
        elseif enemyStrength > 0 then
            level = 1
        end
    end

    self.threatLevel = level
    self.enemyStrength = enemyStrength
    self.hostiles = hostiles
    local heal = DefenseManager.hostileHeal(hostiles)
    -- Hostiles that heal more a tick than this room's defenders and towers can ever hit for
    -- cannot be killed from here: a neighbouring colony sends help (Colony:aidRoom).
    local outmatched = heal > 0 and heal >= self:fieldableDamage()

    local rmem = room.name and DefenseManager.ensureRoomMemory(room.name)
    if rmem then
        local prevLastSeen = (rmem.threat and rmem.threat.lastSeen) or 0
        rmem.threat = {
            level = level,
            count = count,
            strength = enemyStrength,
            heal = heal,
            outmatched = outmatched or nil,
            want = self:desiredDefenders(),
            lastSeen = (count > 0 and (screeps.Game.time or 0)) or prevLastSeen,
        }
    end

    return level, hostiles
end

---The hits a tick hostiles can heal between them, each healer at its own range of 1.
---@param hostiles Creep[]
---@return integer
function DefenseManager.hostileHeal(hostiles)
    local heal = 0
    for _, c in ipairs(hostiles) do
        for _, part in ipairs(c.body or {}) do
            local ptype = (type(part) == "table" and part.type) or part
            local alive = type(part) ~= "table" or part.hits == nil or part.hits > 0
            if alive and ptype == screeps.PART.HEAL then
                heal = heal + HEAL_POWER
            end
        end
    end
    return heal
end

---The damage a tick of an attacker body: its ATTACK and RANGED_ATTACK parts.
---@param body BodyPartType[]|nil
---@return integer
function DefenseManager.bodyDamage(body)
    local dmg = 0
    for _, p in ipairs(body or {}) do
        if p == screeps.PART.ATTACK then
            dmg = dmg + ATTACK_POWER
        elseif p == screeps.PART.RANGED_ATTACK then
            dmg = dmg + RANGED_ATTACK_POWER
        end
    end
    return dmg
end

---The most damage a tick this room can field: its towers at their weakest, and as many
---defenders as it wants of the body its energy capacity builds.
---@return integer
function DefenseManager:fieldableDamage()
    local room = self.room
    local towers = #structuresOf(room, screeps.STRUCTURE.TOWER)
    local body = DefenseManager.buildDefenderBody(room.energyCapacityAvailable or 300)
    return towers * TOWER_MIN_DAMAGE + self:desiredDefenders() * DefenseManager.bodyDamage(body)
end

---Determine desired number of defender creeps for the room based on assessed threat (up to 4).
---@return integer
function DefenseManager:desiredDefenders()
    if self.threatLevel == 0 or #self.hostiles == 0 then
        return 0
    end
    local count = #self.hostiles
    if self.threatLevel >= 3 then
        return math.min(4, math.max(3, count))
    elseif self.threatLevel == 2 then
        return math.min(3, math.max(2, count))
    end
    return math.min(2, math.max(1, count))
end

---Run coordinated tower actions: focus-fire hostiles -> heal friendlies -> repair critical structures.
function DefenseManager:runTowers()
    local room = self.room
    local myStructures = scanRoom(room, screeps.FIND.MY_STRUCTURES) ---@type Structure[]
    if not myStructures or #myStructures == 0 then
        return
    end

    ---@type StructureTower[]
    local towers = {}
    for _, s in ipairs(myStructures) do
        if s.structureType == screeps.STRUCTURE.TOWER then
            table.insert(towers, s --[[@as StructureTower]])
        end
    end
    if #towers == 0 then
        return
    end

    -- 1. Coordinated focus-fire on hostiles.
    if #self.hostiles > 0 then
        local spawns = scanRoom(room, screeps.FIND.MY_SPAWNS) ---@type StructureSpawn[]
        local anchor = (spawns and spawns[1] and spawns[1].pos) or towers[1].pos
        local primaryTarget = DefenseManager.selectFocusHostile(self.hostiles, anchor)

        if primaryTarget then
            for _, tower in ipairs(towers) do
                tower:attack(primaryTarget)
            end
        end
        return
    end

    -- 2. Heal most injured friendly creep.
    local myCreeps = scanRoom(room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    local mostInjured = nil
    local lowestRatio = 1.0
    for _, c in ipairs(myCreeps) do
        if c.hits and c.hitsMax and c.hitsMax > 0 and c.hits < c.hitsMax then
            local ratio = c.hits / c.hitsMax
            if ratio < lowestRatio then
                lowestRatio = ratio
                mostInjured = c
            end
        end
    end

    if mostInjured then
        for _, tower in ipairs(towers) do
            tower:heal(mostInjured)
        end
        return
    end

    -- 3. Repair critical structures while keeping an energy reserve for defense.
    local repairTarget
    for _, tower in ipairs(towers) do
        if DefenseManager.getUsedEnergy(tower.store) > 300 then
            if not repairTarget then
                repairTarget = self:selectTowerRepairTarget()
                if not repairTarget then return end
            end
            tower:repair(repairTarget)
        end
    end
end

---Activate Safe Mode if the Spawn is damaged or threatened with no active defenders.
---@param defenderCount integer
---@return boolean
function DefenseManager:checkSafeMode(defenderCount)
    local room = self.room
    if not room or self.threatLevel == 0 or #self.hostiles == 0 then
        return false
    end
    local ctrl = room.controller
    if not ctrl or not ctrl.my or not ctrl.activateSafeMode then
        return false
    end
    if ctrl.safeMode and ctrl.safeMode > 0 then
        return false
    end
    if ctrl.safeModeCooldown and ctrl.safeModeCooldown > 0 then
        return false
    end
    if (ctrl.safeModeAvailable or 0) <= 0 then
        return false
    end

    local spawns = scanRoom(room, screeps.FIND.MY_SPAWNS) ---@type StructureSpawn[]
    local spawn = spawns[1]
    if not spawn then
        return false
    end

    local needSafeMode = false
    if spawn.hits and spawn.hitsMax and spawn.hits < spawn.hitsMax then
        needSafeMode = true
    elseif (defenderCount or 0) == 0 and spawn.pos then
        for _, h in ipairs(self.hostiles) do
            if h.pos and spawn.pos:getRangeTo(h) <= 4 then
                needSafeMode = true
                break
            end
        end
    end

    if needSafeMode then
        return ctrl:activateSafeMode() == screeps.OK
    end
    return false
end

---Build a combat defender body scaled to available energy budget.
---@param budget integer
---@return BodyPartType[]|nil
function DefenseManager.buildDefenderBody(budget, c)
    if c and c.defense and DefenseManager.kitersOnly(c.defense.hostiles) then
        local ranged = DefenseManager.buildRangedDefenderBody(budget)
        if ranged then
            return ranged
        end
    end
    if budget < 130 then
        return nil
    end
    if budget < 190 then
        return { screeps.PART.ATTACK, screeps.PART.MOVE }
    end

    ---@type BodyPartType[]
    local body = {}
    local cost = 0

    ---@param parts BodyPartType[]
    ---@param partCost integer
    ---@return boolean
    local function addParts(parts, partCost)
        if cost + partCost <= budget and (#body + #parts) <= 16 then
            for _, p in ipairs(parts) do
                table.insert(body, p)
            end
            cost = cost + partCost
            return true
        end
        return false
    end

    if budget >= 510 then
        addParts({ screeps.PART.TOUGH, screeps.PART.TOUGH, screeps.PART.ATTACK, screeps.PART.ATTACK, screeps.PART.ATTACK, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE }, 510)
    elseif budget >= 320 then
        addParts({ screeps.PART.TOUGH, screeps.PART.ATTACK, screeps.PART.ATTACK, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE }, 320)
    else
        addParts({ screeps.PART.TOUGH, screeps.PART.ATTACK, screeps.PART.MOVE, screeps.PART.MOVE }, 190)
    end

    local addRanged = false
    while #body <= 12 do
        local added
        if addRanged then
            added = addParts({ screeps.PART.RANGED_ATTACK, screeps.PART.MOVE }, 200)
        else
            added = addParts({ screeps.PART.TOUGH, screeps.PART.ATTACK, screeps.PART.MOVE, screeps.PART.MOVE }, 190)
        end
        if not added then
            if not addParts({ screeps.PART.ATTACK, screeps.PART.MOVE }, 130) then
                break
            end
        end
        addRanged = not addRanged
    end

    ---@type BodyPartType[]
    local ordered = {}
    for _, p in ipairs(body) do
        if p == screeps.PART.TOUGH then
            table.insert(ordered, p)
        end
    end
    for _, p in ipairs(body) do
        if p ~= screeps.PART.TOUGH then
            table.insert(ordered, p)
        end
    end

    return ordered
end

---True when hostiles shoot and none strikes in melee: a kiter keeps out of a melee defender's reach
---while it shoots it down, and trades shots with a ranged one.
---@param hostiles Creep[]|nil
---@return boolean
function DefenseManager.kitersOnly(hostiles)
    local ranged = false
    for _, h in ipairs(hostiles or {}) do
        for _, part in ipairs(h.body or {}) do
            local ptype = (type(part) == "table" and part.type) or part
            local alive = type(part) ~= "table" or part.hits == nil or part.hits > 0
            if alive and ptype == screeps.PART.ATTACK then
                return false
            elseif alive and ptype == screeps.PART.RANGED_ATTACK then
                ranged = true
            end
        end
    end
    return ranged
end

---A defender for kiters: TOUGH, then RANGED_ATTACK and MOVE in pairs with a MOVE to spare.
---@param budget integer
---@return BodyPartType[]|nil
function DefenseManager.buildRangedDefenderBody(budget)
    if budget < 250 then
        return nil
    end
    local body, cost = {}, 50
    if budget >= 260 then
        body[1], cost = screeps.PART.TOUGH, 60
    end
    local pairs_ = 0
    while cost + 200 <= budget and pairs_ < 10 do
        body[#body + 1] = screeps.PART.RANGED_ATTACK
        cost, pairs_ = cost + 200, pairs_ + 1
    end
    for _ = 1, pairs_ + 1 do
        body[#body + 1] = screeps.PART.MOVE
    end
    return body
end

---Build a heavy offensive assault bruiser body (TOUGH + ATTACK + 1:1 MOVE, up to 24 parts).
---@param budget integer
---@return BodyPartType[]|nil
function DefenseManager.buildAssaultBody(budget)
    if budget < 320 then
        return nil
    end
    ---@type BodyPartType[]
    local body = {}
    local cost = 0
    local toughCount = math.min(4, budget // 280)
    for _ = 1, toughCount do
        if cost + 60 <= budget then
            table.insert(body, screeps.PART.TOUGH)
            cost = cost + 10
        end
    end
    local attackCount = 0
    while cost + 130 <= budget and (#body + attackCount + 2) <= 24 do
        table.insert(body, screeps.PART.ATTACK)
        cost = cost + 80
        attackCount = attackCount + 1
        cost = cost + 50
    end
    cost = cost - (attackCount * 50)
    if attackCount == 0 then
        return { screeps.PART.TOUGH, screeps.PART.ATTACK, screeps.PART.ATTACK, screeps.PART.MOVE, screeps.PART.MOVE }
    end
    local moveCount = math.min(24 - #body, math.max(attackCount + (toughCount // 2), (budget - cost) // 50))
    for _ = 1, moveCount do
        if cost + 50 <= budget then
            table.insert(body, screeps.PART.MOVE)
            cost = cost + 50
        end
    end
    return body
end

---Build a combat healer body (HEAL + 1:1 MOVE, up to 20 parts) for assault squads.
---@param budget integer
---@return BodyPartType[]|nil
function DefenseManager.buildHealerBody(budget)
    if budget < 300 then
        return nil
    end
    ---@type BodyPartType[]
    local body = {}
    local cost = 0
    local healCount = 0
    while cost + 300 <= budget and (#body + healCount + 2) <= 20 do
        table.insert(body, screeps.PART.HEAL)
        cost = cost + 250
        healCount = healCount + 1
        cost = cost + 50
    end
    cost = cost - (healCount * 50)
    if healCount == 0 then
        return { screeps.PART.HEAL, screeps.PART.MOVE }
    end
    local moveCount = math.min(20 - #body, math.max(healCount, (budget - cost) // 50))
    for _ = 1, moveCount do
        if cost + 50 <= budget then
            table.insert(body, screeps.PART.MOVE)
            cost = cost + 50
        end
    end
    return body
end

---Build a siege dismantler body (TOUGH + WORK + 1:1 MOVE, up to 24 parts) to breach enemy towers/spawns/ramparts.
---@param budget integer
---@return BodyPartType[]|nil
function DefenseManager.buildDismantlerBody(budget)
    if budget < 300 then
        return nil
    end
    ---@type BodyPartType[]
    local body = {}
    local cost = 0
    local toughCount = 0
    local workCount = 0

    -- Front-loaded TOUGH padding when budget supports a real siege unit.
    if budget >= 500 then
        local wantTough = math.min(4, budget // 350)
        for _ = 1, wantTough do
            if cost + 60 <= budget and (#body + toughCount + 2) <= 24 then
                table.insert(body, screeps.PART.TOUGH)
                cost = cost + 60 -- 10 TOUGH + 50 reserved MOVE
                toughCount = toughCount + 1
            end
        end
    end

    while cost + 150 <= budget and (#body + toughCount + workCount + 2) <= 24 do
        table.insert(body, screeps.PART.WORK)
        cost = cost + 150 -- 100 WORK + 50 reserved MOVE
        workCount = workCount + 1
    end
    if workCount == 0 then
        return { screeps.PART.WORK, screeps.PART.WORK, screeps.PART.MOVE, screeps.PART.MOVE }
    end

    -- Reclaim reserved MOVE budget and append MOVE parts at the back.
    local needMove = toughCount + workCount
    cost = cost - (needMove * 50)
    local moveCount = math.min(24 - #body, math.max(needMove, (budget - cost) // 50))
    for _ = 1, moveCount do
        if cost + 50 <= budget then
            table.insert(body, screeps.PART.MOVE)
            cost = cost + 50
        end
    end
    return body
end

return DefenseManager
