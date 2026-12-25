-- Durable builder assignments. Only IDs and plain values enter creep memory.
local sc = require('screeps')
local scan = require('room_scan')
local structures = require('structures')
local BuildPlan = require('build_plan')
local Plans = require('plans')
local candidatesKey = {} -- room wrappers, unlike orders, live for one tick
local workMove = { range = 3, maxOps = 2000, reusePath = 5 }
-- After a failed move: a site reached the long way round, through swamp, needs a wider
-- search than 500 ops, which would otherwise fail on every site and every builder.
local wideMove = { range = 3, maxOps = 4000, reusePath = 5 }
-- Moves in a row that bring a builder no nearer its site by range before it gives the site up.
-- A route round a wall can lead away for dozens of tiles, as from a source in a pocket that
-- opens only on the far side of the room.
local DETOUR_MOVES = 50
local function candidates(room, priority)
    if room[candidatesKey] then return room[candidatesKey] end
    local list = {}
    for _, site in ipairs(scan(room, sc.FIND.MY_CONSTRUCTION_SITES)) do
        list[#list+1] = {target=site, action='build', step='build', rank=priority(site.structureType)}
    end
    local cap = math.min(50000, ((room.controller and room.controller.level) or 1)*10000)
    for _, s in ipairs(structures.damaged(room)) do
        local ratio = s.hits/s.hitsMax
        if s.structureType == sc.STRUCTURE.RAMPART and s.hits < cap then
            list[#list+1] = {target=s,action='repair',rank=102+s.hits/cap,limit=cap,step='rampart'}
        elseif s.structureType ~= sc.STRUCTURE.RAMPART and s.structureType ~= sc.STRUCTURE.WALL and ratio < 0.8 then
            list[#list+1] = {target=s,action='repair',rank=100+ratio,limit=s.hitsMax*0.8,step='repair'}
        end
    end
    room[candidatesKey] = list
    return list
end

-- Plans the builder's work and gives it the order for the first step; nil for none, when it is to
-- upgrade the controller ("upgrade") or has no CPU to plan ("budget"). The second result says which.
local function assign(agent, now, priority)
    local skip = agent.memory.builderCooldown or {}
    for id, untilTick in pairs(skip) do if now >= untilTick then skip[id] = nil end end
    -- The best candidate for each step: which of its kind is chosen here, which kind by the plan.
    local bests = {} ---@type table<string, { c: table, score: number, distance: number }>
    for _, c in ipairs(candidates(agent.room, priority)) do
        if not skip[c.target.id] then
            local d = agent.creep.pos:getRangeTo(c.target)
            -- Within a tier, prefer build work already in range to a journey. The tier
            -- still comes first: a road beside the builder must not outrank an extension.
            local score = c.rank
            if c.action=='build' and d<=3 then score=score-0.5 end
            local b = bests[c.step]
            if not b or score < b.score or (score==b.score and (d < b.distance or (d==b.distance and c.target.id < b.c.target.id))) then
                bests[c.step] = {c=c, score=score, distance=d}
            end
        end
    end
    local facts = {}
    for step in pairs(bests) do facts[step] = 1 end
    local name, why = Plans.first(BuildPlan.WORK, facts)
    local chosen = name and bests[name]
    if not chosen then return nil, name or why end
    local best, distance = chosen.c, chosen.distance
    -- After a failed job, select by reachable work rather than by geometric
    -- distance. One bounded multi-goal search tests the alternatives together.
    if next(skip) and distance>3 and sc.PathFinder then
        local options, goals = {}, {}
        for _, c in ipairs(candidates(agent.room, priority)) do
            if c.action==best.action and not skip[c.target.id] then options[#options+1]=c end
        end
        table.sort(options,function(a,b) return a.rank<b.rank or (a.rank==b.rank and a.target.id<b.target.id) end)
        for i=1,math.min(#options,64) do goals[i]={pos=options[i].target.pos,range=3} end
        local route=sc.PathFinder.search(agent.creep.pos,goals,{maxOps=wideMove.maxOps,roomCallback=require('hive').structureCosts})
        if route and not route.incomplete then
            local endpoint=route.path[#route.path] or agent.creep.pos
            for i=1,#goals do
                if endpoint:getRangeTo(options[i].target)<=3 then best=options[i];break end
            end
        end
    end
    Plans.made(agent.memory.role or 'builder', best.step)
    agent.memory.builderOrder = {v=1,room=agent.room.name,target=best.target.id,action=best.action,limit=best.limit}
    return best.target, best.step
end

-- backoff waits 2^failures ticks before the next try. A creep that did not move tries again at
-- once: Hive.moveTo routes round creeps only after consecutive ticks stuck, so waiting between
-- tries kept a builder on the path through a creep that never moves.
local function blocked(agent, o, now, backoff)
    o.failures = (o.failures or 0)+1
    if o.failures >= 3 then
        local skip = agent.memory.builderCooldown or {}
        skip[o.target] = now+50
        agent.memory.builderCooldown, agent.memory.builderOrder = skip, nil
        Plans.ended(agent.memory.role or 'builder', 'blocked')
    elseif backoff then
        o.retry = now+2^o.failures
    end
end

return function(agent, priority)
    local creep, mem, now = agent.creep, agent.memory, sc.Game.time
    if not mem.working then
        if mem.builderOrder then mem.builderOrder.x=nil end
        agent:acquireWorkerEnergy(false)
        return
    end
    local o = mem.builderOrder
    local target = o and o.v==1 and o.room==agent.room.name and sc.Game.getObjectById(o.target)
    if not target or (o.action=='repair' and target.hits >= math.min(o.limit,target.hitsMax)) then
        -- Its site is built or its structure repaired, or lost.
        if o then Plans.ended(mem.role or 'builder', 'done') end
        mem.builderOrder=nil
        local step
        target,step=assign(agent,now,priority)
        if step=='upgrade' then
            agent:upgradeRoomController()
            agent:notePlan(step, agent.room.controller and agent.room.controller.id)
            return
        elseif not target then
            Plans.made(mem.role or 'builder', step or 'none')
            return
        end
        agent:notePlan(nil)
        o=mem.builderOrder
    end
    local rc=creep[o.action](creep,target)
    if rc==sc.OK then o.x,o.failures,o.retry,o.closest,o.detour=nil,nil,nil,nil,nil; return end
    if rc~=sc.ERR.NOT_IN_RANGE then
        mem.builderOrder=nil
        Plans.ended(mem.role or 'builder', 'refused')
        return
    end
    if o.x then
        local stationary=o.x==creep.pos.x and o.y==creep.pos.y
        o.x=nil
        if stationary then
            -- Try again this tick: Hive.moveTo needs consecutive ticks stuck to route round creeps.
            blocked(agent,o,now)
            if mem.builderOrder~=o then return end
        else
            local d=creep.pos:getRangeTo(target)
            if not o.closest or d<o.closest then
                o.closest,o.detour,o.failures,o.retry=d,0,nil,nil
            else
                -- Actual movement can still be an incomplete route oscillating
                -- around a wall. Allow detours, but not for the creep's lifetime.
                o.detour=(o.detour or 0)+1
                if o.detour>=DETOUR_MOVES then o.detour=0;blocked(agent,o,now,true);return end
            end
        end
    end
    if (creep.fatigue or 0)>0 or (o.retry or 0)>now then return end
    rc=require('hive').moveTo(creep,target,((o.failures or 0)>0 or (o.detour or 0)>0) and wideMove or workMove)
    if rc==sc.OK then o.x,o.y=creep.pos.x,creep.pos.y
    elseif rc~=sc.ERR.TIRED then blocked(agent,o,now,true) end
end
