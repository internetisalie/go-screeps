-- Staff the room's energy pipeline. A stationary miner requires both a
-- source container and a hauling commitment; mobile harvesting is the
-- bootstrap method. Primitives describe roster commitments, not spawn intents.
local available, htn = pcall(require, 'htn')
local goal
if available then
    local function role(name, minimum, effect)
        return htn.primitive(name, minimum, effect, {})
    end
    goal = htn.compound('supplyRoom',
        {role('miner', {capacity=550, containers=1}, {stationary=1}),
         role('miningHaulers', {stationary=1}, {})},
        {role('harvester', {}, {}), role('carrier', {needsCarrier=1}, {})},
        {role('harvester', {}, {})})
end

return function(memory, sources, containers, capacity, needsCarrier, now)
    local key = table.concat({sources, containers, capacity >= 550 and 1 or 0, needsCarrier and 1 or 0}, ':')
    local old = memory.energyPlan
    if old and old.v==1 and old.key==key and (not old.retry or now<old.retry) then return old end
    local plan = {v=1,key=key,harvester=math.min(3,math.max(2,sources)),hauler=needsCarrier and 1 or 0,miner=0}
    if goal then
        local steps = htn.plan(goal,{capacity=capacity,containers=containers,needsCarrier=needsCarrier and 1 or 0})
        if steps then
            plan.steps=steps
            plan.harvester,plan.hauler=0,0
            for _,step in ipairs(steps) do
                if step.name=='miner' then
                    plan.miner=math.min(sources,containers)
                    plan.harvester=containers<sources and 1 or 0
                elseif step.name=='miningHaulers' then plan.hauler=math.max(2,plan.miner)
                elseif step.name=='carrier' then plan.hauler=1
                elseif step.name=='harvester' then plan.harvester=math.min(3,math.max(2,sources)) end
            end
        else
            -- A budget stop must not leave spawning without a viable roster.
            plan.retry=now+10
        end
    end
    memory.energyPlan=plan
    return plan
end
