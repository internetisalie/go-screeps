-- Invaders, as an NPC script: processor/intents/creeps/invaders/*.js, the same AI the engine
-- runs in Go (internal/engine/invaders.go). Healers keep the raid alive; the others go for the
-- nearest hostile, through ramparts and walls when there is no other way, and break the owned
-- structure in their path. Raids themselves (when, how big, which bodies) stay in the engine.

-- Owned structures a creep breaks through on its way (ControllerStructures, spawns aside).
local BREAKABLE = {
  extension = true, link = true, road = true, constructedWall = true, rampart = true,
  storage = true, tower = true, container = true, extractor = true,
}

-- Intents are issued in the engine's action order, one per kind, as intents.set keeps them:
-- a later intent of a kind replaces the earlier one before either is validated.
local ORDER = { "heal", "rangedHeal", "dismantle", "attack", "rangedAttack", "suicide" }

-- Directions by {dx, dy}: TOP 1 clockwise to TOP_LEFT 8.
local DIRS = {
  [-1] = { [-1] = 8, [0] = 7, [1] = 6 },
  [0] = { [-1] = 1, [1] = 5 },
  [1] = { [-1] = 2, [0] = 3, [1] = 4 },
}

local function dist(a, b)
  return math.max(math.abs(a.x - b.x), math.abs(a.y - b.y))
end

local function sign(n)
  return n > 0 and 1 or (n < 0 and -1 or 0)
end

local function directionTo(from, to)
  return DIRS[sign(to.x - from.x)][sign(to.y - from.y)] or 0
end

local function hasPart(creep, part)
  for _, p in ipairs(creep.body or {}) do
    if p.type == part then
      return true
    end
  end
  return false
end

-- ctx is pretick.js's context: the room's objects sorted into the lists the AI uses, and the
-- intents of the creep being run.
local function newContext(npc)
  local ctx = {
    npc = npc, objects = npc.objects(),
    invaders = {}, healers = {}, hostiles = {}, fortifications = {}, spawns = {},
  }
  for _, o in ipairs(ctx.objects) do
    if o.type == "creep" then
      if not o.spawning then
        if o.user == npc.user then
          ctx.invaders[#ctx.invaders + 1] = o
          if npc.hasActiveBodyparts(o, "heal") then
            ctx.healers[#ctx.healers + 1] = o
          end
        elseif o.user ~= "3" then
          ctx.hostiles[#ctx.hostiles + 1] = o
        end
      end
    elseif o.type == "rampart" or o.type == "constructedWall" then
      ctx.fortifications[#ctx.fortifications + 1] = o
    elseif o.type == "controller" then
      ctx.controller = o
    elseif o.type == "spawn" then
      ctx.spawns[#ctx.spawns + 1] = o
    end
  end
  return ctx
end

local function set(ctx, kind, target)
  ctx.intents[kind] = target or true
end

local function issue(ctx, c)
  local npc = ctx.npc
  for _, kind in ipairs(ORDER) do
    local target = ctx.intents[kind]
    if target == true then
      npc[kind](c)
    elseif target then
      npc[kind](c, target)
    end
  end
  if ctx.move ~= 0 then
    npc.move(c, ctx.move)
  end
end

-- flee.js: step away from hostiles closer than rng, if there is a way.
local function flee(ctx, c, rng)
  local near = {}
  for _, h in ipairs(ctx.hostiles) do
    if dist(c, h) < rng then
      near[#near + 1] = h
    end
  end
  if #near == 0 then
    return false
  end
  local dir = ctx.npc.flee(c, near, rng)
  if dir ~= 0 then
    ctx.move = dir
    return true
  end
  return false
end

-- moveTo sets a move toward target and reports whether there was a step to take.
local function moveTo(ctx, c, target, opts)
  local dir = ctx.npc.moveTo(c, target, opts)
  if dir ~= 0 then
    ctx.move = dir
  end
  return dir ~= 0
end

local function hitAdjacent(ctx, c)
  for _, h in ipairs(ctx.hostiles) do
    if dist(c, h) <= 1 then
      set(ctx, "attack", h)
      return
    end
  end
end

-- findAttack.js's search for a hostile: by path ignoring creeps, then through fortifications,
-- then through any destructible structure; it closes in on the one found unless, without
-- ATTACK, it is already in range 3.
local function findHostile(ctx, c, haveAttack)
  local function ignoreFortifications(_, cm)
    for _, f in ipairs(ctx.fortifications) do
      cm:set(f.x, f.y, 0)
    end
  end
  local tries = {
    { ignoreRoads = true, ignoreCreeps = true },
    { ignoreRoads = true, costCallback = ignoreFortifications },
    { ignoreRoads = true, ignoreDestructibleStructures = true },
  }
  if #ctx.hostiles == 0 then
    return nil
  end
  for _, opts in ipairs(tries) do
    local t = ctx.npc.findClosestByPath(c, ctx.hostiles, opts)
    if t then
      if haveAttack or dist(c, t) > 3 then
        moveTo(ctx, c, t, opts)
      end
      return t
    end
  end
end

-- checkPath: whether a path to target's tile gets there. A path to a bare position that ends
-- beside it counts as arriving.
local function reaches(ctx, c, target)
  local path = ctx.npc.findPath(c, { { x = target.x, y = target.y } }, {})
  local last = path[#path]
  if last then
    return dist(last, target) <= 1
  end
  return dist(c, target) == 1
end

-- findAttack.js with no hostile to go for: walk at a spawn no path reaches, or, when every
-- spawn is reachable and someone owns the room, suicide.
local function headForSpawn(ctx, c)
  local unreachable = {}
  for _, s in ipairs(ctx.spawns) do
    if not reaches(ctx, c, s) then
      unreachable[#unreachable + 1] = s
    end
  end
  if #unreachable == 0 and ctx.controller and ctx.controller.user then
    set(ctx, "suicide")
    return
  end
  if #unreachable > 0 then
    moveTo(ctx, c, unreachable[1], { ignoreRoads = true, ignoreDestructibleStructures = true })
  end
end

-- The end of findAttack.js: a creep that can hit structures goes for the owned structure,
-- other than a spawn, on the next tile of its path.
local function breakThrough(ctx, c, haveAttack)
  local npc = ctx.npc
  local haveWork = npc.hasActiveBodyparts(c, "work")
  if not haveAttack and not haveWork then
    return
  end
  local path = npc.movePath(c)
  if not path then
    return
  end
  local step = path[1]
  for _, o in ipairs(ctx.objects) do
    if BREAKABLE[o.type] and o.x == step.x and o.y == step.y then
      if npc.hasActiveBodyparts(c, "ranged_attack") then
        set(ctx, "rangedAttack", o)
      end
      set(ctx, haveWork and "dismantle" or "attack", o)
      return
    end
  end
end

-- findAttack.js.
local function attack(ctx, c)
  local npc = ctx.npc
  local haveAttack = npc.hasActiveBodyparts(c, "attack")
  if not haveAttack and npc.hasActiveBodyparts(c, "ranged_attack") and flee(ctx, c, 3) then
    return
  end

  local target
  if 2 * c.hits < c.hitsMax and #ctx.healers > 0 and not haveAttack then
    local opts = { ignoreRoads = true }
    local t = npc.findClosestByPath(c, ctx.healers, opts)
    if t and moveTo(ctx, c, t, opts) then
      target = t
    end
  end
  if haveAttack then
    hitAdjacent(ctx, c)
  end
  if not target then
    target = findHostile(ctx, c, haveAttack)
  end
  if not target then
    headForSpawn(ctx, c)
    return
  end

  set(ctx, "attack", target)
  breakThrough(ctx, c, haveAttack)
end

local function invadersWhere(ctx, keep)
  local out = {}
  for _, i in ipairs(ctx.invaders) do
    if keep(i) then
      out[#out + 1] = i
    end
  end
  return out
end

-- The most damaged invader within range 3, the first of them on a tie.
local function healNearby(ctx, c)
  local best
  for _, i in ipairs(ctx.invaders) do
    if dist(i, c) <= 3 and (best == nil or i.hitsMax - i.hits > best.hitsMax - best.hits) then
      best = i
    end
  end
  if not best then
    return
  end
  set(ctx, dist(c, best) <= 1 and "heal" or "rangedHeal", best)
end

local function closest(ctx, c, list, opts)
  if #list == 0 then
    return nil
  end
  return ctx.npc.findClosestByPath(c, list, opts or {})
end

-- healer.js.
local function heal(ctx, c)
  local npc = ctx.npc
  healNearby(ctx, c)

  if 2 * c.hits < c.hitsMax then
    if not flee(ctx, c, 4) then
      local mates = invadersWhere(ctx, function(i) return i.id ~= c.id and npc.hasActiveBodyparts(i, "heal") end)
      local t = closest(ctx, c, mates)
      if t then
        moveTo(ctx, c, t, { range = 1 })
      end
    end
    return
  end

  local t = closest(ctx, c, invadersWhere(ctx, function(i) return i.hits < i.hitsMax end))
  if not t then
    if flee(ctx, c, 4) then
      return
    end
    t = closest(ctx, c, invadersWhere(ctx, function(i) return i.id ~= c.id and not npc.hasActiveBodyparts(i, "heal") end))
  end
  if not t then
    set(ctx, "suicide")
    return
  end
  if dist(c, t) <= 1 then
    ctx.move = directionTo(c, t)
  else
    moveTo(ctx, c, t, { range = 1 })
  end
end

-- shootAtWill.js: a ranged attack on the weakest hostile in range.
local function shootAtWill(ctx, c)
  if not ctx.npc.hasActiveBodyparts(c, "ranged_attack") then
    return
  end
  local target
  for _, h in ipairs(ctx.hostiles) do
    if dist(c, h) <= 3 and (target == nil or h.hits < target.hits) then
      target = h
    end
  end
  if target then
    set(ctx, "rangedAttack", target)
  end
end

return function(npc)
  local ctx = newContext(npc)
  for _, c in ipairs(npc.creeps()) do
    ctx.intents, ctx.move = {}, 0
    if hasPart(c, "heal") then
      heal(ctx, c)
    else
      attack(ctx, c)
    end
    shootAtWill(ctx, c)
    issue(ctx, c)
  end
end
