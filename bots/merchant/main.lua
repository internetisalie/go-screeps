-- main.lua: the merchant, an economic rival (docs/strategy.md): the starter's economy and
-- industry without its assault, plus the market module, which undercuts other sellers, claims
-- rooms for new minerals and contests deposits.
return require("mix") { "defense", "economy", "scouting", "remotes", "expansion", "market", "industry", "deposits" }
