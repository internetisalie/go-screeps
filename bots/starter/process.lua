-- Room-local process state lives in ordinary Memory so intervals survive restores.
-- Urgent transitions bypass throttling. Mature tasks get a bounded delay when
-- overloaded; this is cooperative admission, not a VM execution timeout.
local function due(memory, id, interval, urgent, game)
    local jobs = memory.processes
    if not jobs then jobs = {}; memory.processes = jobs end
    local job = jobs[id]
    local now = game.time or 0
    if not job then job = {firstDue=now}; jobs[id] = job end
    local dueAt = job.due or job.firstDue
    if not urgent and now < dueAt then return false end
    local cpu = game.cpu
    if not urgent and now < dueAt + interval and cpu and cpu.getUsed
        and cpu.getUsed() + (job.cost or 0) >= (cpu.limit or 2) then return false end
    return job
end

return function(memory,name,id,interval,urgent,game,work)
    local job = due(memory,id,interval,urgent,game)
    if not job then return end
    local clock = game.cpu and game.cpu.getUsed
    local start = clock and clock()
    work()
    if start then job.cost = 0.75*(job.cost or 0) + 0.25*(clock()-start) end
    -- Offset the first periodic refresh so rooms initialized together do not
    -- keep doing their roster calculations on the same tick.
    local offset = 0
    if not job.due then
        for i=1,#name do offset=(offset*31+name:byte(i))%interval end
    end
    job.due = (game.time or 0) + interval + offset
end
