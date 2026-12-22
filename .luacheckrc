-- luacheck's settings for the bots (make lint-lua); LuaLS checks the types (.luarc.json).
std = "lua54"
max_line_length = false
-- Definitions for LuaLS: declarations with no bodies.
exclude_files = { "bots/types" }
-- A scenario file defines its tests and scenes as globals, and reads the sim module as one.
files["bots/scenarios"] = {
    read_globals = { "sim" },
    ignore = { "11[12]/test_.*", "131/test_.*", "11[12]/scene_.*", "131/scene_.*" },
}
