local sc = require('screeps')
local H = {}
local ENERGY = sc.RESOURCE.ENERGY
local ranges = {pickup=1,withdraw=1,transfer=1,harvest=1,build=3,repair=3,upgradeController=3}
local moves = {[1]={range=1,reusePath=8,maxOps=2000},[3]={range=3,reusePath=8,maxOps=2000}}
-- A target behind a long detour is out of reach of a 500-op search, whose partial path ends at
-- the tile nearest by range, often a dead end. A creep stuck there searches once more with
-- room for the detour before the job is given up.
local wideMoves = {[1]={range=1,reusePath=8,maxOps=4000},[3]={range=3,reusePath=8,maxOps=4000}}

-- Moves plan through other creeps: two creeps meeting head-on in a one-tile corridor, or at a
-- room edge, each saw the other as a wall, neither ordered a move, and the swap the engine makes
-- for two creeps moving into each other's tiles never happened. A creep that has not moved for
-- STUCK_TICKS ticks it tried to move in is behind one that is not moving, so it plans round
-- creeps, from scratch, for AVOID_TICKS ticks. A creep stuck again within RESTUCK_TICKS of its
-- last detour ending walked back into the same jam, as behind a hub parked for good in the one
-- corridor to its target, with the detour round it cut short: each time it avoids twice as
-- long, up to AVOID_TICKS * 2^MAX_DOUBLINGS.
local STUCK_TICKS = 2
local AVOID_TICKS = 5
local RESTUCK_TICKS = 20
local MAX_DOUBLINGS = 4
local BLOCK_TICKS = 50
local variants = setmetatable({}, {__mode='k'})
local NO_OPTS = {}

-- The moveTo options for opts: planned round creeps (avoid) or through them, and within the
-- creep's room (local_). Built once per opts table and kept with it.
local function variant(opts,avoid,local_)
    if opts.ignoreCreeps~=nil and not local_ then return opts end
    local set=variants[opts]
    if not set then set={};variants[opts]=set end
    local key=(avoid and 'avoid' or 'free')..(local_ and '1' or '')
    local v=set[key]
    if not v then
        v={}
        for k,x in pairs(opts) do v[k]=x end
        if opts.ignoreCreeps==nil then
            v.ignoreCreeps=not avoid
            if avoid then v.reusePath=0 end
        end
        if local_ then v.maxRooms=1 end
        set[key]=v
    end
    return v
end

-- Whether a way round creeps leads all the way to the target in creep's room. With the one way
-- out of a pocket blocked, the search gives a part of a way, to the dead end nearest the target
-- by range; from there it gives one back, and the creep paced between the two while it avoided.
local function wayRound(creep,a,b,v)
    local x,y,range=a,b,v.range or 1
    if type(a)~='number' then local p=a.pos or a;x,y=p.x,p.y end
    local path=creep.pos:findPathTo(x,y,v)
    local last=path[#path] or creep.pos
    return math.max(math.abs(last.x-x),math.abs(last.y-y))<=math.max(range,1)
end

---Like creep:moveTo, as moveTo(creep, target, opts) or moveTo(creep, x, y, opts), planning
---through other creeps unless the creep is stuck or opts.ignoreCreeps says otherwise.
function H.moveTo(creep,a,b,c)
    local opts
    if type(a)=='number' then opts=c else opts=b end
    opts=opts or NO_OPTS
    local m=creep.memory or {}
    local now=sc.Game.time
    local pos=creep.pos
    local s=m.stuck
    if s and s.t==now-1 and s.x==pos.x and s.y==pos.y and s.r==pos.roomName then
        if (creep.fatigue or 0)==0 then s.n=s.n+1 end
    elseif s and (s.avoid or 0)>now then
        s.n=0
    else
        s={n=0,k=s and s.k,last=s and (s.avoid or s.last)}
    end
    s.t,s.x,s.y,s.r=now,pos.x,pos.y,pos.roomName
    if s.n>=STUCK_TICKS then
        if s.last and now-s.last<=RESTUCK_TICKS then s.k=math.min((s.k or 0)+1,MAX_DOUBLINGS) else s.k=0 end
        s.avoid=now+AVOID_TICKS*2^s.k
        s.last=s.avoid
    end
    m.stuck=s
    -- A target in the creep's room is reached within it: a route through the next room, as
    -- round a jam, would leave a creep whose role works one room where its role cannot see.
    local tp=type(a)=='number' and pos or (a.pos or a)
    local local_=opts.maxRooms==nil and tp.roomName==pos.roomName
    local avoid=opts.ignoreCreeps==nil and (s.avoid or 0)>now
    if avoid and local_ and not wayRound(creep,a,b,variant(opts,true,true)) then avoid=false end
    local v=variant(opts,avoid,local_)
    local rc
    if type(a)=='number' then rc=creep:moveTo(a,b,v) else rc=creep:moveTo(a,v) end
    -- Round creeps there may be no way at all, as in a corridor one tile wide with a creep
    -- coming the other way. Move through them: two creeps moving into each other's tiles swap.
    if avoid and rc==sc.ERR.NO_PATH then
        v=variant(opts,false,local_)
        if type(a)=='number' then rc=creep:moveTo(a,b,v) else rc=creep:moveTo(a,v) end
    end
    return rc
end

-- A resolved order never owns the role's state machine. A changed room, role,
-- load boundary, or stale target returns control to the bot's policy. Its second result is
-- whether the action itself was done, not a step towards it.
local function execute(creep, o, target)
    local rc
    if o.action=='withdraw' or o.action=='transfer' then rc=creep[o.action](creep,target,ENERGY)
    else rc=creep[o.action](creep,target) end
    if rc==sc.OK then
        o.failures,o.retry,o.x=nil,nil,nil
        return true,true
    end
    if rc~=sc.ERR.NOT_IN_RANGE then return false end
    local now=sc.Game.time
    if (creep.fatigue or 0)>0 or (o.retry or 0)>now then return true end
    local pos=creep.pos
    if o.x==pos.x and o.y==pos.y then o.failures=(o.failures or 0)+1
    elseif o.x then o.failures=nil end
    -- memory.wideTo outlives the job, which is rebuilt every review: a narrow search from
    -- part way along the detour would lead back into the dead end.
    local m=creep.memory
    local wide=m.wideTo==o.id
    if (o.failures or 0)>=3 then
        -- Long enough to reach another target: a shorter block lapsed on the way, the policy
        -- chose the blocked target again, and the creep walked back and forth between them.
        if wide then m.blockedJob={id=o.id,untilTick=now+BLOCK_TICKS};return false end
        m.wideTo,o.failures,wide=o.id,nil,true
    end
    o.x,o.y=pos.x,pos.y
    rc=H.moveTo(creep,target,(wide and wideMoves or moves)[o.range]);if rc~=sc.OK then o.retry=now+2^(o.failures or 0) end
    return true
end

function H.act(creep,action,target)
    local m=creep.memory
    local blocked=m.blockedJob
    if blocked and blocked.id==target.id and blocked.untilTick>sc.Game.time then return false end
    local o={v=1,id=target.id,action=action,range=ranges[action],room=creep.room.name,role=m.role,review=sc.Game.time+15}
    m.job=o
    local ok,done=execute(creep,o,target)
    if not ok then m.job=nil;return false end
    return true,done
end

-- Gives creep the job it will do next and sets off for it, on a tick on which it has acted already:
-- a creep acts and moves in one tick. In range it waits, as a second action might undo the first.
function H.aim(creep,action,target)
    local m=creep.memory
    local blocked=m.blockedJob
    if blocked and blocked.id==target.id and blocked.untilTick>sc.Game.time then m.job=nil;return end
    local o={v=1,id=target.id,action=action,range=ranges[action],room=creep.room.name,role=m.role,review=sc.Game.time+15}
    m.job=o
    if (creep.fatigue or 0)==0 and creep.pos:getRangeTo(target)>o.range then
        o.x,o.y=creep.pos.x,creep.pos.y
        H.moveTo(creep,target,(m.wideTo==o.id and wideMoves or moves)[o.range])
    end
end

function H.resume(creep, delivering)
    local m=creep.memory;local o=m.job
    if not o then return false end
    if o.v==1 and ranges[o.action] and o.room==creep.room.name and o.role==m.role and sc.Game.time<o.review then
        local target=sc.Game.getObjectById(o.id)
        if target then
            local store=creep.store
            local gathering=o.action=='harvest' or o.action=='pickup' or o.action=='withdraw'
            local phaseMatches = delivering == nil or delivering ~= gathering
            -- A store with no room for energy, as a creep with no CARRY part, gives nil.
            if phaseMatches and ((gathering and (store:getFreeCapacity(ENERGY) or 0)>0) or (not gathering and (store:getUsedCapacity(ENERGY) or 0)>0)) then
                local ok,done=execute(creep,o,target)
                if ok then return true,done end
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
        if game.time>=due and (not game.cpu or not game.cpu.getUsed or game.cpu.getUsed()<(game.cpu.limit or 2) or game.time>=due+period or not c.memory.plan and not c.memory.raiderPlan) then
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
-- Print a decision once, when it changes, not every tick: Memory.notices
-- keeps the last value reported under each key. A message starting with
-- "WARN:" or "ERROR:" is logged at that level.
function H.notice(memory,key,value,message)
    local n=memory.notices or {};memory.notices=n
    if n[key]==value then return end
    n[key]=value
    if message then print(message) end
end

-- Report an attack on a colony when it starts, and that it is over once the
-- room has been quiet for ATTACK_QUIET ticks, so a raid that comes and goes
-- reads as one attack. The bot decides what counts as an attack, so a passing
-- scout does not.
local ATTACK_QUIET=100
function H.noticeThreat(memory,room,attack,count,strength)
    local n=memory.notices or {};memory.notices=n
    local key,now='threat:'..room,(sc.Game and sc.Game.time) or 0
    if attack then
        n['threatSeen:'..room]=now
        H.notice(memory,key,true,string.format('WARN: %s under attack: %d hostiles, strength %d',room,count,strength))
    elseif n[key] and now-(n['threatSeen:'..room] or 0)>=ATTACK_QUIET then
        n['threatSeen:'..room]=nil
        H.notice(memory,key,nil,room..': attack over')
    end
end
-- PathFinder.search sees terrain only; a road planner's roomCallback adds the room's roads at
-- cost 1 and its obstacles, built or planned, at 255. Creeps are left out.
local OBSTACLES = {spawn=true,extension=true,constructedWall=true,link=true,storage=true,
    tower=true,controller=true,keeperLair=true,invaderCore=true,observer=true,powerSpawn=true,
    lab=true,terminal=true,nuker=true,factory=true,powerBank=true}
function H.structureCosts(roomName)
    local room=sc.Game.rooms[roomName]
    if not room then return nil end
    local cm=sc.PathFinder.CostMatrix.new()
    for _,s in ipairs(room:find(sc.FIND.STRUCTURES)) do
        local t,p=s.structureType,s.pos
        if OBSTACLES[t] or (t=='rampart' and not s.my and not s.isPublic) then cm:set(p.x,p.y,255)
        elseif t=='road' and cm:get(p.x,p.y)==0 then cm:set(p.x,p.y,1) end
    end
    for _,s in ipairs(room:find(sc.FIND.MY_CONSTRUCTION_SITES)) do
        if OBSTACLES[s.structureType] then cm:set(s.pos.x,s.pos.y,255) end
    end
    return cm
end

return H
