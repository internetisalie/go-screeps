-- Source keepers, as an NPC script: processor/intents/creeps/keepers/pretick.js, the same AI
-- the engine runs in Go (internal/engine/keepers.go). Each keeper guards the source or mineral
-- it remembers, or the first within 5, and attacks every player's creep that comes in reach.

-- NPC users: invaders and keepers leave each other alone.
local NPC = { ["2"] = true, ["3"] = true }

-- What a ranged mass attack would do at each range, against one ranged attack's 10.
local massDamage = { [0] = 10, [1] = 10, [2] = 4, [3] = 1 }

local function dist(a, b)
  return math.max(math.abs(a.x - b.x), math.abs(a.y - b.y))
end

-- _.min(list, 'hits'): the first with the fewest hits.
local function weakest(list)
  local best
  for _, e in ipairs(list) do
    if best == nil or e.hits < best.hits then
      best = e
    end
  end
  return best
end

local function guarded(npc, keeper, resources)
  local id = npc.getMemory(keeper, "sourceId")
  if id then
    local s = npc.object(id)
    if s then
      return s
    end
  end
  for _, r in ipairs(resources) do
    if dist(keeper, r) <= 5 then
      npc.setMemory(keeper, "sourceId", r.id)
      return r
    end
  end
end

local function attack(npc, keeper, melee, ranged)
  local t = weakest(melee)
  if t then
    npc.attack(keeper, t)
  end
  if #ranged == 0 then
    return
  end
  local mass = 0
  for _, h in ipairs(ranged) do
    mass = mass + massDamage[dist(keeper, h)]
  end
  if mass > 13 then
    npc.rangedMassAttack(keeper)
  else
    npc.rangedAttack(keeper, weakest(ranged))
  end
end

local function tickKeeper(npc, keeper, objects)
  local resources, melee, ranged = {}, {}, {}
  for _, o in ipairs(objects) do
    if o.type == "source" or o.type == "mineral" then
      resources[#resources + 1] = o
    elseif o.type == "creep" and not NPC[o.user] then
      local d = dist(keeper, o)
      if d <= 1 then
        melee[#melee + 1] = o
      end
      if d <= 3 then
        ranged[#ranged + 1] = o
      end
    end
  end

  local source = guarded(npc, keeper, resources)
  if source and dist(source, keeper) > 1 then
    local dir = npc.moveTo(keeper, source, { range = 1, reusePath = 50 })
    if dir > 0 then
      npc.move(keeper, dir)
    else
      npc.setMemory(keeper, "move", nil)
    end
  end

  attack(npc, keeper, melee, ranged)
end

return function(npc)
  local objects = npc.objects()
  for _, keeper in ipairs(npc.creeps()) do
    tickKeeper(npc, keeper, objects)
  end
end
