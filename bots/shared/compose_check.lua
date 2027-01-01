-- compose_check.lua: a composition checked against the contract in compose.lua before its bot is
-- built, so a broken mix fails when it loads rather than idling silently in a match.

local MODULE_FIELDS <const> = {
    name = "string", roles = "table", needs = "table", provides = "table",
    adopt = "function", sense = "function", orders = "function", goals = "function", wants = "function", urgent = "function",
    requests = "function", decorate = "function", run = "function", report = "function",
}

local ROLE_FIELDS <const> = {
    priority = "number", body = "function", run = "function", minCost = "number",
    prespawn = "number", deferrable = "boolean", first = "boolean", spawnMemory = "function",
}

local COMPOSITION_FIELDS <const> = {
    modules = "table", defaultRole = "string", newRoom = "function", arbiter = "string",
    primarySpawn = "function", spawns = "function", starveAfter = "number", roster = "function",
    everyRoom = "function", isOwned = "function", plan = "function", planPeriod = "number",
    background = "function", bucketSave = "number", bucketCritical = "number",
    afterTick = "function", namePrefix = "string", homeOf = "function", adoptUnknown = "boolean",
}

local ARBITERS <const> = { fixed = true, scoring = true }

---Each key of t whose value is not of the kind kinds gives it, and when strict, each key kinds
---does not name: a module keeps helpers of its own beside its hooks, a role or a composition not.
---@param where string
---@param t table
---@param kinds table<string, string>
---@param problems string[]
---@param strict boolean
local function checkFields(where, t, kinds, problems, strict)
    local keys = {}
    for k in pairs(t) do keys[#keys + 1] = tostring(k) end
    table.sort(keys)
    for _, k in ipairs(keys) do
        local kind, got = kinds[k], type(t[k])
        if not kind then
            if strict then
                problems[#problems + 1] = string.format("%s has an unknown field %s", where, k)
            end
        elseif got ~= kind then
            problems[#problems + 1] = string.format("%s: %s is a %s, want a %s", where, k, got, kind)
        end
    end
end

---A list of names, sorted.
local function sortedKeys(t)
    local out = {}
    for k in pairs(t) do out[#out + 1] = k end
    table.sort(out)
    return out
end

---The module's roles, each with the fields the arbiter needs.
local function checkRoles(m, fixed, problems)
    for _, name in ipairs(sortedKeys(type(m.roles) == "table" and m.roles or {})) do
        local spec, where = m.roles[name], "module " .. tostring(m.name) .. " role " .. name
        if type(spec) ~= "table" then
            problems[#problems + 1] = where .. " is not a table"
        else
            checkFields(where, spec, ROLE_FIELDS, problems, true)
            if spec.body == nil then problems[#problems + 1] = where .. " has no body" end
            if spec.run == nil then problems[#problems + 1] = where .. " has no run" end
            if fixed and spec.priority == nil then
                problems[#problems + 1] = where .. " has no priority, which the fixed arbiter needs"
            end
        end
    end
end

---Each fact has one provider, as each role has one owner; and what a module needs, a fact or a
---role, some module in the mix provides or owns.
local function checkFacts(modules, owned, problems)
    local providers = {}
    for _, m in ipairs(modules) do
        for _, f in ipairs(type(m.provides) == "table" and m.provides or {}) do
            if providers[f] then
                problems[#problems + 1] = string.format("fact %s is provided by %s and %s", f, providers[f], tostring(m.name))
            end
            providers[f] = tostring(m.name)
        end
    end
    for _, m in ipairs(modules) do
        for _, f in ipairs(type(m.needs) == "table" and m.needs or {}) do
            if not providers[f] and not owned[f] then
                problems[#problems + 1] = string.format("module %s needs %s, which no module in the mix provides",
                    tostring(m.name), f)
            end
        end
    end
end

---Every module, its roles and the facts between them.
local function checkModules(spec, problems)
    if type(spec.modules) ~= "table" or #spec.modules == 0 then
        problems[#problems + 1] = "the composition has no modules"
        return {}
    end
    local fixed, owned, seen = spec.arbiter ~= "scoring", {}, {}
    for i, m in ipairs(spec.modules) do
        if type(m) ~= "table" then
            problems[#problems + 1] = string.format("module %d is a %s, want a table", i, type(m))
        else
            local where = "module " .. tostring(m.name or i)
            checkFields(where, m, MODULE_FIELDS, problems, false)
            if m.name == nil then problems[#problems + 1] = where .. " has no name" end
            if m.name and seen[m.name] then problems[#problems + 1] = where .. " is listed twice" end
            seen[m.name or i] = true
            checkRoles(m, fixed, problems)
            for _, role in ipairs(sortedKeys(type(m.roles) == "table" and m.roles or {})) do
                if owned[role] then
                    problems[#problems + 1] = string.format("role %s is claimed by %s and %s", role, owned[role], tostring(m.name))
                end
                owned[role] = tostring(m.name)
            end
        end
    end
    checkFacts(spec.modules, owned, problems)
    return owned
end

---Every problem with spec, in one error.
---@param spec Composition
return function(spec)
    local problems = {}
    checkFields("the composition", spec, COMPOSITION_FIELDS, problems, true)
    if spec.arbiter ~= nil and not ARBITERS[spec.arbiter] then
        problems[#problems + 1] = string.format("arbiter %s is not fixed or scoring", tostring(spec.arbiter))
    end
    for _, f in ipairs({ "newRoom", "primarySpawn" }) do
        if spec[f] == nil then problems[#problems + 1] = "the composition has no " .. f end
    end
    local owned = checkModules(spec, problems)
    if spec.defaultRole ~= nil and not owned[spec.defaultRole] then
        problems[#problems + 1] = string.format("default role %s is owned by no module", tostring(spec.defaultRole))
    end
    if #problems > 0 then
        error("compose: " .. table.concat(problems, "; "), 0)
    end
end
