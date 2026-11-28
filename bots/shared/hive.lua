local sc = require('screeps')
local H = {}
local ENERGY = sc.RESOURCE.ENERGY
local ranges = {pickup=1,withdraw=1,transfer=1,harvest=1,build=3,repair=3,upgradeController=3}
local moves = {[1]={range=1,reusePath=8,maxOps=500},[3]={range=3,reusePath=8,maxOps=500}}

function H.begin(game)
    if not sc.continueOrders then return end
    -- During bootstrap a single transfer can change the entire spawn policy.
    local n=0
    for _ in pairs(game.creeps or {}) do
        n=n+1
        if n>=8 then sc.continueOrders(6);return end
    end
end

-- A resolved order never owns the role's state machine. A changed room, role,
-- load boundary, or stale target returns control to the bot's policy.
local function execute(creep, o, target)
    local rc
    if o.action=='withdraw' or o.action=='transfer' then rc=creep[o.action](creep,target,ENERGY)
    else rc=creep[o.action](creep,target) end
    if rc==sc.OK then
        o.failures,o.retry,o.x=nil,nil,nil
        return true
    end
    if rc~=sc.ERR.NOT_IN_RANGE then return false end
    local now=sc.Game.time
    if (creep.fatigue or 0)>0 or (o.retry or 0)>now then return true end
    local pos=creep.pos
    if o.x==pos.x and o.y==pos.y then o.failures=(o.failures or 0)+1
    elseif o.x then o.failures=nil end
    if (o.failures or 0)>=3 then
        creep.memory.blockedJob={id=o.id,untilTick=now+12};return false
    end
    o.x,o.y=pos.x,pos.y
    rc=creep:moveTo(target,moves[o.range]);if rc~=sc.OK then o.retry=now+2^(o.failures or 0) end
    return true
end

function H.act(creep,action,target)
    local m=creep.memory
    local blocked=m.blockedJob
    if blocked and blocked.id==target.id and blocked.untilTick>sc.Game.time then return false end
    local o={v=1,id=target.id,action=action,range=ranges[action],room=creep.room.name,role=m.role,review=sc.Game.time+15}
    m.job=o
    if not execute(creep,o,target) then m.job=nil;return false end
    return true
end

function H.resume(creep)
    local m=creep.memory;local o=m.job
    if not o then return false end
    if o.v==1 and ranges[o.action] and o.room==creep.room.name and o.role==m.role and sc.Game.time<o.review then
        local target=sc.Game.getObjectById(o.id)
        if target then
            local store=creep.store
            local gathering=o.action=='harvest' or o.action=='pickup' or o.action=='withdraw'
            if (gathering and store:getFreeCapacity(ENERGY)>0) or (not gathering and store:getUsedCapacity(ENERGY)>0) then
                if execute(creep,o,target) then return true end
            end
        end
    end
    m.job=nil;return false
end

-- One room gets the first background planning slot each tick. Persist the
-- rotation and due times; under load do not starve a due room indefinitely.
function H.maintain(memory,game,rooms,work,period)
    if #rooms==0 then return end
    table.sort(rooms,function(a,b)return a.room.name<b.room.name end)
    local k=memory.kernel or {cursor=0,due={}};memory.kernel=k
    for n=1,#rooms do
        local i=(k.cursor+n-1)%#rooms+1;local c=rooms[i];local name=c.room.name
        local due=k.due[name] or game.time;k.due[name]=due
        if game.time>=due and (not game.cpu or not game.cpu.getUsed or game.cpu.getUsed()<2 or game.time>=due+period or not c.memory.plan and not c.memory.raiderPlan) then
            local done=work(c);k.cursor=i;k.due[name]=game.time+(done==false and 1 or period);return
        end
    end
end
-- A road connection is a unit of background work. Draft memory contains only
-- coordinates, a cursor and string keys (safe across JSON save/restore).
function H.advanceRoads(memory,key,spawn,route)
    local d=memory.layoutDraft
    if not d or d.plan.spawnX~=spawn.pos.x or d.plan.spawnY~=spawn.pos.y then memory.layoutDraft=nil;return nil end
    local goal=d.goals[d.cursor]
    if goal then
        for _,p in ipairs(route(goal) or {}) do
            local k=p.x..':'..p.y
            if not d.used[k] then d.used[k]=true;d.plan.roads[#d.plan.roads+1]={x=p.x,y=p.y} end
        end
        d.cursor=d.cursor+1
    end
    if d.cursor>#d.goals then memory[key]=d.plan;memory.layoutDraft=nil end
    return memory[key]
end
return H
