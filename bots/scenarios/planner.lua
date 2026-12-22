-- Room planning: layouts that must leave the room usable.

local sim = require("sim")

---Rows for a room whose only exit is on the bottom edge, x 27-37, behind a narrow pocket:
---row 46 opens at x 37-41 only, so of row 47 (where the exit wall goes) only the tiles
---near x 37 connect the room to the exit.
local function pocketRows()
    local rows = {}
    for y = 0, 49 do
        local r = {}
        for x = 0, 49 do
            local open
            if y == 0 or x == 0 or x == 49 then
                open = false
            elseif y <= 45 then
                open = true
            elseif y == 46 then
                open = x >= 37 and x <= 41
            elseif y == 47 then
                open = (x >= 27 and x <= 37) or x == 40
            else
                open = x >= 27 and x <= 37
            end
            r[#r + 1] = open and "." or "#"
        end
        rows[#rows + 1] = table.concat(r)
    end
    return rows
end

-- The exit wall's rampart gate went at the middle of the exit run, x 31-33 on row 47, with rock
-- above it, and walls on the only tiles that connect: the wall sealed the room's exit, and
-- remote creeps waited a lifetime for a path out (seed 1, W10N6, from about 75,000 ticks).
function test_starter_exit_gate_is_reachable()
    sim.room("W9N7", { rows = pocketRows(), sources = { { 10, 10 }, { 40, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 4 })
    local plan
    for _ = 1, 100 do
        sim.tick()
        local rooms = sim.memory("Starter").rooms
        plan = rooms and rooms.W9N7 and rooms.W9N7.plan
        if plan and plan.perimeterPlanned then
            break
        end
    end
    assert(plan and plan.perimeterPlanned, "no exit walls planned after 100 ticks")
    local gates = {}
    for item in string.gmatch(plan.perimeter, "[^;]+") do
        local x, y, stype = string.match(item, "^(%d+),(%d+),(.*)$")
        if tonumber(y) == 47 and stype == "rampart" then
            gates[#gates + 1] = tonumber(x)
        end
    end
    table.sort(gates)
    assert(#gates > 0, "no gate on row 47: " .. plan.perimeter)
    local reachable = false
    for _, x in ipairs(gates) do
        reachable = reachable or (x >= 36 and x <= 37)
    end
    assert(reachable, "gates at x " .. table.concat(gates, ",") .. " on row 47; only 36-37 connect")
end

-- Rooms from long matches (seed and room name), where the plan's buildings, once all built,
-- cut off open ground: rings of extension bays closed in the spawn, a band of them sealed a
-- source away, and exit walls cut off ground near the edges. Creeps sent there waited out
-- their lives (sim-bench -idle, from about 200,000 ticks).
local cutOffRooms = {
  { name = "s1_W10N8", controller = { 22, 12 }, sources = { { 33, 28 }, { 35, 17 } }, rows = {
    "########...........################...........####",
    "########...........####.....#####.............####",
    "########...........####..~~~.##...............####",
    "############.....######..~~~~~~~~~~~~~~~~~~~######",
    "############......######.~~~~~~~~~~~~~~~~~~~######",
    "############......########~~~~~~~~~~~~~~~~~#######",
    "#############.....#########~~~~~~~~~~~~~~~~####~##",
    "##############.....#########~~~~~~~~~~~~~~~###~~~#",
    "###############.....#########~~~~~~~~~~~~~~.#~~~~#",
    "################.....########~~~~~~~~~~..~~~~~~~~#",
    "#################.....######..~~..~~~~....~~~~~~~#",
    "################........###................~~~~~~#",
    "################........###.........##.....~~~~~~#",
    "###############.........###........####...~~~~~~~#",
    "###############........#####.......#####..~~~~~~~#",
    "###############........#####........#####..~~~~~.#",
    "##...##########.~~......####...........#######...#",
    "#.....#########~~~~~....#####...........#######..#",
    "..........####~~~~~~~...#####...........##########",
    "........~~~~~~~~~~~~~....###............##########",
    "........~~~~~~~~~~~~~...................##########",
    ".........~~~~~~~~~~~....................##########",
    ".............~~~~~~............##......###########",
    "..............~~~.............####.....###########",
    ".................##...........####......##########",
    "....................~.........####......##########",
    "....................~.........####......#######...",
    "###..................~........##........#######...",
    "###...................~.................######....",
    "###..##.........~~~~...~...~............######....",
    "##..###........~~~~~~.~~~~~~............######....",
    "##..###......~~~~~~~~~~~~~~~............######....",
    "#.........~~~~~~~~~~~~~~~~~~.............#####....",
    "#........~~~~~~~~~~~~~~~~~~~.............####.....",
    "#........~~~~~~~~~~~~~~~~~~~..............##....##",
    "##.......~~~~~~~~~~~~~~~~~~~....................##",
    "##......~~~~~~~~~~....~~~~~~...................###",
    "###.....~~~~~~~~~.....~~~~~~...................###",
    "###....~~~~~~~~~~....~~~~~~~...................###",
    "###..~~~~~~~~~~~~...~~~..~~....................###",
    "###.~~~~~~~~~~~~~...~~.........................###",
    "###..~~~~~~~~~~~~~.............................###",
    "###...~~~~~~~~~~~~~~.............####..........###",
    "###....##~~~~~~~~~~~..........########.~~~.....###",
    "###...####~~~~..~~~~..........#########.~......###",
    "###...####~~~###.~~~...........#########.......###",
    "##....####~~~####................########.....####",
    "##....####~~~###############......################",
    "###..######~##################....################",
    "##############################....################",
  } },
  { name = "s2_W10N5", controller = { 42, 5 }, sources = { { 39, 27 }, { 17, 9 } }, rows = {
    "############.......####################.........##",
    "#####......#.......##########.........#.........##",
    "####...............#########....................##",
    "####........##...##########...............########",
    "#####......###...#########..................######",
    "##############....#######......#######......######",
    "##############.....####.......#########.....######",
    "##############................#########.....######",
    "#############................#########.......#####",
    "#############................#######..........####",
    "#############................######...........####",
    "...##.~~####........#######...#####..........#####",
    "...#..~~~##........#########...#####.......#######",
    ".......~~~~~......##########.....##.......########",
    ".........~~......###########..............########",
    ".................###########..............########",
    ".............#...###########..............########",
    "#...........##...###########..............########",
    "#........~~.##...############..............####...",
    "##.......~~###...############...............###...",
    "###..#########...#####......##................#...",
    "#############~...####........####.................",
    "############~~~~~~##..........####................",
    "###########~~~~~~~~...........######..........####",
    "##########~~~~~~~~~...........#######.......######",
    "#########~~~~~~~~~............#######.......######",
    "#########~~~~~~~~.............######........######",
    "#########.~~~~~~..............####.............###",
    "########..~~~~~..............####........~~.....##",
    "####.....~~~~~..............#####.......~~~~.....#",
    "###......~~~~~.........##########......~~~~~.....#",
    "###......~~~~~........##########.......~~~~~.....#",
    "###.....~~~~~~........##########.......~~~~~~....#",
    "###....~~~~~~~........##########........~~~~~~...#",
    "##.....~~~~~~.........#########..........~~~~~~..#",
    "#......~~~~~..........#########...~~.....~~~~~~..#",
    "#......~~~~..........#########.~~~~~~....~~~~~...#",
    "#......~~~...........#########~~~~~~~~.##.~~.....#",
    "#......~~~...........########~~~~~~~~~####.......#",
    "#......~~~...........########~~~~~~~~~####.......#",
    "#......~~~~..........########~~~~~~~~..##........#",
    "#......~~~~~.........#########~~~................#",
    "#......~~~~~~.......###########..................#",
    "##.....~~~~~~~.....##############................#",
    "###....~~~~~~~...#################...............#",
    "###....~~~~~~...##################...............#",
    "###....~~~~~~.#####################..............#",
    "####...~.......#####################.............#",
    "#####..........######################...........##",
    "########.......########################.........##",
  } },
  { name = "s4_W8N5", controller = { 41, 15 }, sources = { { 28, 33 }, { 22, 41 } }, rows = {
    "############........##############################",
    "############........######.....~~#####...#########",
    "############........####......~~~~##......####..##",
    "###################..........~~~~~~~~~...........#",
    "#####...##########...........~~~~~~~~~~..........#",
    "####.....########............~~~~~~~~~~..........#",
    "###.......######..............~~~~~~~~............",
    "###..........~...............~~~~~~~~.............",
    "###.........~~~..........~~~~~~~..................",
    "###........~~~~.........~~~~~~~...................",
    "..........~~~~~.........~~~~~~~...................",
    ".........~~~~~~~........~~~~~~~...................",
    ".........~~~~~~~~~~~...~~~~~~~~...................",
    "...~.....~~~~~~~~~~~~~~~~~~~~~~..................#",
    "#~~~~.....~~~~~~~~~~~~~~~~~~~~~..............~~~.#",
    "#~~~~......~~~~~~~~~~~~~~~~~~~~.............~~~~~#",
    "#~~~~.......~~~~~~~~~~~~~~~~~~~............~~~~~~#",
    "##~~~......~~~~~~~~~~~~~~~~~~~~........###~~~~~~##",
    "###~~.....~~~~~~~~~~~~~~~~~~~~~........###.~~~~~##",
    "#########.~~~~~~~~~~~~~~~~~~~~~.............~~~###",
    "##########~~~~~~~~~~~~~~~~~~~~~~.............~~###",
    "##########~~~~~~~~~~~~~~...~~~~~~~.............###",
    "###########~~~~~~~~~~~~.....~~~~~~~............###",
    "###########~~~~~~~~~~~.......~~~~~~~...........###",
    "##########~~~~~~~~~~~.........~~~~~~~..........###",
    "########.~~~~~~~~~~~~.........~~~~~~~~.........###",
    "#######...~~~~~~~~~~~.........~~~~~~~~~~~~~~~~~.##",
    "#######....~~~~~~~~~~~.......~~~~~~~~~~~~~~~~~~~.#",
    "#######.....~~~~~..##~~.....~~~~~~~~~~~~~~~~~~~~~#",
    "########..........####.......~~~~~~~~~~~~~~~~~~~~#",
    "########..~.......#####.......~~~~~~~~~~~~~~~~~~~#",
    "#########.~........####........~~~~~~~~~~~~~~~~~~#",
    "###..#####..........##.........~~~~~~~~~~~~~~~~~##",
    "##....####.....~~~~~............~~~~~~~~~~~~~~~...",
    "#.....####....~~~~~~~~...........##~~~~~~~~~~~~...",
    "#.....####...~~~~~~~~~~..###....####~~~##..~~.#...",
    "#.....###...~~~~~~~~~~~.####...###########...##...",
    "#......#....~~~~~~~~~~~.####...###################",
    "#..........~~~~~~~~~~~...##....###################",
    "#.~~~~~~..~~~~~~~~~~...........###################",
    "#.~~~~~~~~~~~~~~~...............##############~~##",
    "##~~~~~~~~~~~..###.........~~~...############~~~~#",
    "##.~~~~~~~~~.########....~~~~~~...######~~##~~~~~#",
    "###~~~~~~~~~############.~~~~~~....####~~~~~~~~~~#",
    "###~~~~~~~~~############.~~~~~~....#####~~~~~~~~.#",
    "##~~~~~~~~~~############..~~~~....#######~~~~....#",
    "#..~~~..~~~##############..~~....########........#",
    "#.........#################......................#",
    "##.......###################.............#......##",
    "###############################..........#########",
  } },
}

---Adds the tiles of a packed plan list to out; only its walls when onlyWalls is set.
---@param packed string|nil
---@param out table<integer, boolean>
---@param onlyWalls? boolean
local function parse(packed, out, onlyWalls)
    if type(packed) ~= "string" then
        return
    end
    for item in string.gmatch(packed, "[^;]+") do
        local x, y, stype = string.match(item, "^(%d+),(%d+),?(.*)$")
        if not onlyWalls or stype == "constructedWall" then
            out[tonumber(x) * 50 + tonumber(y)] = true
        end
    end
end

---Tiles reachable from beside (sx, sy), with rock and the tiles in blocked impassable.
---@param rows string[]
---@param blocked table<integer, boolean>
---@return table<integer, boolean>
local function reach(rows, blocked, sx, sy)
    local function open(x, y)
        return x >= 0 and x <= 49 and y >= 0 and y <= 49 and rows[y + 1]:sub(x + 1, x + 1) ~= "#"
            and not blocked[x * 50 + y]
    end
    local seen, queue, head = {}, {}, 1
    local function visit(x, y)
        local k = x * 50 + y
        if not seen[k] and open(x, y) then
            seen[k] = true
            queue[#queue + 1] = k
        end
    end
    for dx = -1, 1 do
        for dy = -1, 1 do
            visit(sx + dx, sy + dy)
        end
    end
    while head <= #queue do
        local k = queue[head]
        head = head + 1
        for dx = -1, 1 do
            for dy = -1, 1 do
                visit(k // 50 + dx, k % 50 + dy)
            end
        end
    end
    return seen
end

---Plans the room and fails if the plan, all built, cuts off ground the spawn could reach.
local function check(r)
    sim.room("W9N7", { rows = r.rows, controller = r.controller, sources = r.sources })
    sim.bot("Starter", "starter", "W9N7", { level = 4 })
    local plan
    for _ = 1, 100 do
        sim.tick()
        local rooms = sim.memory("Starter").rooms
        local rmem = rooms and rooms.W9N7
        plan = rmem and rmem.plan
        if plan and plan.perimeterPlanned and not rmem.layoutDraft then
            break
        end
    end
    assert(plan and plan.perimeterPlanned, "no exit walls planned after 100 ticks")

    local fixed = { [r.controller[1] * 50 + r.controller[2]] = true, [plan.spawnX * 50 + plan.spawnY] = true }
    for _, s in ipairs(r.sources) do
        fixed[s[1] * 50 + s[2]] = true
    end
    local planned = {}
    parse(plan.extensions, planned)
    parse(plan.towers, planned)
    parse(plan.links, planned)
    parse(plan.perimeter, planned, true)
    if type(plan.storage) == "table" then
        planned[plan.storage.x * 50 + plan.storage.y] = true
    end
    local built = {}
    for k in pairs(fixed) do
        built[k] = true
    end
    for k in pairs(planned) do
        built[k] = true
    end

    local before, after = reach(r.rows, fixed, plan.spawnX, plan.spawnY), reach(r.rows, built, plan.spawnX, plan.spawnY)
    local lost = {}
    for k in pairs(before) do
        if not after[k] and not planned[k] then
            lost[#lost + 1] = (k // 50) .. "," .. (k % 50)
        end
    end
    table.sort(lost)
    assert(#lost == 0, #lost .. " tiles cut off: " .. table.concat(lost, " ", 1, math.min(#lost, 12)))

    -- The hauler of a bay stands on a road at its centre.
    local bays, roads = {}, {}
    parse(plan.bays, bays)
    parse(plan.roads, roads)
    for k in pairs(bays) do
        assert(roads[k], "no road at bay centre " .. (k // 50) .. "," .. (k % 50))
    end
end

function test_starter_plan_keeps_room_connected_s1_W10N8()
    check(cutOffRooms[1])
end

function test_starter_plan_keeps_room_connected_s2_W10N5()
    check(cutOffRooms[2])
end

function test_starter_plan_keeps_room_connected_s4_W8N5()
    check(cutOffRooms[3])
end

-- Seed 4, W9N6: the controller sits in a dead-end pocket whose one way in is a diagonal
-- choke. At RCL 6 the checkerboard put five extensions in the pocket, leaving one lane past
-- the controller link; the upgraders stood on it and the haulers filling the pocket's
-- extensions could not get by (60,000 idle creep-ticks in 50,000 ticks, sim-bench -idle).
-- Nothing is planned within upgrade range of the controller.
local w9n6 = {
    "###########.......################################",
    "##....#####.......#######################.......##",
    "#.......###.......######################.........#",
    "#.............~~~..........~~~~~...#####.........#",
    "#............~~~~~........~~~~~~~...#####..~~....#",
    "#...........~~~~~~.......~~~~~~~~...#####..~~~...#",
    "#...........~~~~~........~~~~~~~~....####.~~~~~..#",
    "#...........~~~..........~~~~~~~~~~~~~~~~~~~~~~..#",
    "#.......................~~~~~~~~~~~~~~~~~~~~~~~..#",
    "#...................~~~~~~~~~~~~~~~~~~~~~~~~~~~.##",
    "#...................~~~~~~~~~~~~~~~~~~~~~~~~~.####",
    "#.~~................~~~~##~~~~~~~~~~~~~~~~~~~.####",
    "#~~~~................~~####~~~~~~~~~~~~~~~~~~.####",
    "#~~~~~...............~~####~~~~~~~~~~~~~~~~~~..###",
    "#~~~~~..............~~~~##~~~~~~~~~~~~~~~~~~~..###",
    "...~~~..............~~~~~~~~~~~~~~~~~~~~~~~~~~..##",
    "...~~~.............~~~~~~~~~~~~~~~~~~~~~~~~~~~~~.#",
    "...~~~.....#....#..~~~~~~~~~~~.#~~~~~~~~~~###~~~##",
    "...~~~....###.~...~~~~~~~~~~~~##.~~~~~~~.#########",
    "###.~........~~~~~~~~~~~~~~~~~.#~~~~~~~.#######...",
    "###..........~~~~~~~~~~~~~~~~~~~~~~~~~...######...",
    "###..........~~~~~~~~~~~...~~~~~~~............~...",
    "###..........~~~~~~~~~~.....~~~~~.............~...",
    "###.........~~~~~~~~~~.......~~~..................",
    "####........~~~~~~~~~.........~...................",
    "####........~~~~~~~~~.........~...................",
    "####.......~~~~~~~~~~.........~..................#",
    "###.......~~~~~~~~~~~~.......~##.................#",
    "###...~~~~~~~~~~.####~~.....~####................#",
    "###..~~~~~~~~~~.######~~...~#####................#",
    "###.~~~.~~~~~~~~#################...............##",
    "###~~~.##~~~~~~~~################...............##",
    "###~~~~###~~~~~~~~####..#####...##..##..........##",
    "###~~~~~#####~~~~~~......~~~~...#######.........##",
    "###~~~~~~~####~~~~~.....~~~~~.....#####........###",
    "###~~~~~~~~####~~~......~~~~~~~~...###.........###",
    "###~~~~~~~~####.~.......~~~~~~~~~~~~~~~~~~~....###",
    "###~~~~~~~~####..........~~~~~~~~~~~~~~~~~~~...###",
    "###~~~~~~~~~##............~~~~~~~~~~~~~~~~~~...###",
    "...~~~~~~~~~~......~~......~~~#.~~~~..~~~~~~..####",
    "...~~~~~~~~~~.....~~~~...##..###....###~~~~...####",
    "...~~~~~~~~~~.....~~~~~.########....###~~~~...####",
    "...~~~~~~~~~~......~~~~########.....##~~~~.....###",
    "...~~~~~~~~~~.......~~~######.......##~~~~.....###",
    "...~~~~~~~~~~..........#####........##~~~~~...####",
    "...~~~~~~~~~~...........###........####~~~~...####",
    "...~~~~~~~~~......................#####~~~~....###",
    "...~~~~~~~~######.................######~~~....###",
    "####~~~~~~#######....######......########~~....###",
    "#################....#############################",
}

function test_starter_plan_keeps_upgrade_range_clear()
    sim.room("W9N7", { rows = w9n6, controller = { 30, 33 }, sources = { { 14, 42 }, { 43, 22 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 6, spawn = { 34, 29 } })
    local plan
    for _ = 1, 100 do
        sim.tick()
        local rooms = sim.memory("Starter").rooms
        local rmem = rooms and rooms.W9N7
        plan = rmem and rmem.plan
        if plan and plan.extensions and not rmem.layoutDraft then
            break
        end
    end
    assert(plan and plan.extensions, "no plan after 100 ticks")
    assert(math.max(math.abs(plan.spawnX - 30), math.abs(plan.spawnY - 33)) <= 6,
        "spawn at " .. plan.spawnX .. "," .. plan.spawnY .. " is too far from the controller to test it")
    local planned = {}
    parse(plan.extensions, planned)
    parse(plan.towers, planned)
    local near = {}
    for k in pairs(planned) do
        local x, y = k // 50, k % 50
        if math.max(math.abs(x - 30), math.abs(y - 33)) <= 3 then
            near[#near + 1] = x .. "," .. y
        end
    end
    table.sort(near)
    assert(#near == 0, "planned within range 3 of the controller: " .. table.concat(near, " "))
end

---The tiles of a packed plan list, in order.
---@param packed string|nil
---@return {x: integer, y: integer}[]
local function tiles(packed)
    local out = {}
    for item in string.gmatch(packed or "", "[^;]+") do
        local x, y = string.match(item, "^(%d+),(%d+)")
        out[#out + 1] = { x = tonumber(x), y = tonumber(y) }
    end
    return out
end

local function chebyshev(a, b)
    return math.max(math.abs(a.x - b.x), math.abs(a.y - b.y))
end

---Runs Starter in W9N7 until its plan has a lab stamp; returns the room's memory.
local function labPlan(maxTicks)
    for _ = 1, maxTicks do
        sim.tick()
        local rooms = sim.memory("Starter").rooms
        local rmem = rooms and rooms.W9N7
        if rmem and rmem.plan and rmem.plan.labs then
            return rmem
        end
    end
    error("no lab stamp planned after " .. maxTicks .. " ticks")
end

---Checks the stamp's shape: ten labs, the first two the inputs, every other within range 2 of
---both (runReaction's reach), and each lab beside the stamp's road, which a creep can stand on.
---@return {x: integer, y: integer}[] labs
local function checkStamp(plan)
    local labs, roads = tiles(plan.labs), tiles(plan.labRoads)
    assert(#labs == 10, #labs .. " labs in the stamp")
    assert(#roads >= 1, "no road through the stamp")
    local seen = {}
    for i, lab in ipairs(labs) do
        local k = lab.x * 50 + lab.y
        assert(not seen[k], "two labs at " .. lab.x .. "," .. lab.y)
        seen[k] = true
        if i > 2 then
            assert(chebyshev(lab, labs[1]) <= 2 and chebyshev(lab, labs[2]) <= 2,
                "output lab " .. lab.x .. "," .. lab.y .. " is out of an input's reach")
        end
        local reachable = false
        for _, r in ipairs(roads) do
            reachable = reachable or chebyshev(lab, r) == 1
        end
        assert(reachable, "lab " .. lab.x .. "," .. lab.y .. " is not beside the road")
    end
    return labs
end

---The labs and lab sites in W9N7, by tile, and where its storage and terminal stand.
local function placedLabs()
    local labs, hub = {}, {}
    for _, s in ipairs(sim.structures("W9N7")) do
        if s.type == "lab" then
            labs[s.x * 50 + s.y] = true
        elseif s.type == "storage" or s.type == "terminal" then
            hub[#hub + 1] = s
        end
    end
    return labs, hub
end

-- At RCL 6 the planner chooses a ten-lab stamp and places the first three labs, the two inputs
-- first, away from the storage and terminal the hub works between.
function test_starter_places_lab_stamp_at_rcl6()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 6 })
    local labs = checkStamp(labPlan(150).plan)
    local placed, hub = placedLabs()
    local n = 0
    for _ in pairs(placed) do
        n = n + 1
    end
    assert(n == 3, n .. " labs placed at RCL 6, want 3")
    for i = 1, 3 do
        assert(placed[labs[i].x * 50 + labs[i].y], "stamp lab " .. i .. " not placed")
    end
    assert(#hub >= 1, "no storage")
    for k in pairs(placed) do
        for _, h in ipairs(hub) do
            assert(chebyshev({ x = k // 50, y = k % 50 }, h) >= 2,
                "lab at " .. (k // 50) .. "," .. (k % 50) .. " beside the " .. h.type)
        end
    end
end

-- At RCL 8 all ten stamp labs are placed.
function test_starter_places_ten_labs_at_rcl8()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 8 })
    local labs = checkStamp(labPlan(150).plan)
    sim.tick(5)
    local placed = placedLabs()
    for i, lab in ipairs(labs) do
        assert(placed[lab.x * 50 + lab.y], "stamp lab " .. i .. " at " .. lab.x .. "," .. lab.y .. " not placed")
    end
end

-- A colony that loses its memory plans again and finds the stamp its labs stand on.
function test_starter_lab_stamp_survives_lost_memory()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 6 })
    local before = tiles(labPlan(150).plan.labs)
    sim.memory("Starter", { rooms = {} })
    local after = tiles(labPlan(150).plan.labs)
    for i = 1, #before do
        assert(before[i].x == after[i].x and before[i].y == after[i].y,
            "lab " .. i .. " moved from " .. before[i].x .. "," .. before[i].y .. " to " .. after[i].x .. "," .. after[i].y)
    end
    local placed = placedLabs()
    local n = 0
    for _ in pairs(placed) do
        n = n + 1
    end
    assert(n == 3, n .. " labs after planning again, want 3")
end

-- In the cramped W9N6 layout the stamp still fits, out of the controller's upgrade range, and
-- its labs cut no ground off from the spawn.
function test_starter_lab_stamp_keeps_room_connected()
    sim.room("W9N7", { rows = w9n6, controller = { 30, 33 }, sources = { { 14, 42 }, { 43, 22 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 6, spawn = { 34, 29 } })
    local plan = labPlan(150).plan
    local labs = checkStamp(plan)
    local blocked = { [30 * 50 + 33] = true, [plan.spawnX * 50 + plan.spawnY] = true, [14 * 50 + 42] = true, [43 * 50 + 22] = true }
    parse(plan.extensions, blocked)
    parse(plan.towers, blocked)
    parse(plan.links, blocked)
    parse(plan.perimeter, blocked, true)
    if type(plan.storage) == "table" then
        blocked[plan.storage.x * 50 + plan.storage.y] = true
    end
    local before = reach(w9n6, blocked, plan.spawnX, plan.spawnY)
    local isLab = {}
    for _, lab in ipairs(labs) do
        assert(chebyshev(lab, { x = 30, y = 33 }) > 3, "lab at " .. lab.x .. "," .. lab.y .. " in upgrade range")
        isLab[lab.x * 50 + lab.y] = true
        blocked[lab.x * 50 + lab.y] = true
    end
    local after = reach(w9n6, blocked, plan.spawnX, plan.spawnY)
    for k in pairs(before) do
        assert(after[k] or isLab[k], "the labs cut off " .. (k // 50) .. "," .. (k % 50))
    end
end

-- Labs a colony built before its memory was lost decide the stamp, though a stamp nearer the
-- storage is open: with no labs, the planner puts this room's stamp at 21,17.
function test_starter_lab_stamp_follows_built_labs()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { level = 6, spawn = { 25, 25 } })
    local built = { { x = 29, y = 15 }, { x = 30, y = 16 }, { x = 29, y = 14 } }
    for _, p in ipairs(built) do
        sim.structure { user = "Starter", room = "W9N7", x = p.x, y = p.y, type = "lab" }
    end
    local inStamp = {}
    for _, lab in ipairs(checkStamp(labPlan(150).plan)) do
        inStamp[lab.x * 50 + lab.y] = true
    end
    for _, p in ipairs(built) do
        assert(inStamp[p.x * 50 + p.y], "the built lab at " .. p.x .. "," .. p.y .. " is not in the stamp")
    end
end

---Open rows with walls at the given tiles.
local function openRows(walls)
    local rows = {}
    for y = 0, 49 do
        local row = {}
        for x = 0, 49 do
            row[x + 1] = "."
        end
        rows[y + 1] = row
    end
    for _, w in ipairs(walls) do
        rows[w[2] + 1][w[1] + 1] = "#"
    end
    for y = 1, 50 do
        rows[y] = table.concat(rows[y])
    end
    return rows
end

---A colony whose storage stands alone on open ground at 36,15, away from the rest of its plan.
local function loneStorage(rows)
    sim.room("W9N7", { rows = rows, sources = { { 10, 10 }, { 40, 40 } }, controller = { 10, 40 } })
    sim.bot("Starter", "starter", "W9N7", { level = 6, spawn = { 15, 25 } })
    sim.structure { user = "Starter", room = "W9N7", x = 36, y = 15, type = "storage" }
end

-- With open ground all round the storage, the stamp still leaves the hub's tiles free: no lab
-- within one step of the storage or terminal.
function test_starter_lab_stamp_clears_hub()
    loneStorage(openRows({}))
    local labs = checkStamp(labPlan(150).plan)
    local _, hub = placedLabs()
    for _, lab in ipairs(labs) do
        for _, h in ipairs(hub) do
            assert(chebyshev(lab, h) >= 2, "lab at " .. lab.x .. "," .. lab.y .. " beside the " .. h.type .. " at " .. h.x .. "," .. h.y)
        end
    end
end

-- Walls round the free corner of the stamp nearest the storage (40,14 on open ground) would
-- leave that corner sealed in by labs; the planner takes another stamp.
function test_starter_lab_stamp_seals_no_ground()
    local rows = openRows({ { 41, 13 }, { 41, 14 }, { 41, 15 }, { 40, 15 }, { 39, 15 } })
    loneStorage(rows)
    local plan = labPlan(150).plan
    local labs = checkStamp(plan)
    local blocked, isLab = {}, {}
    for _, st in ipairs(sim.structures("W9N7")) do
        if st.type ~= "road" and st.type ~= "rampart" and st.type ~= "container" and st.type ~= "lab" then
            blocked[st.x * 50 + st.y] = true
        end
    end
    local before = reach(rows, blocked, 15, 25)
    for _, lab in ipairs(labs) do
        isLab[lab.x * 50 + lab.y] = true
        blocked[lab.x * 50 + lab.y] = true
    end
    local after = reach(rows, blocked, 15, 25)
    for k in pairs(before) do
        assert(after[k] or isLab[k], "the labs seal off " .. (k // 50) .. "," .. (k % 50))
    end
end
