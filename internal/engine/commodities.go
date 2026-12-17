package engine

// Deposit, commodity and bar resources: what deposits give, factories make (COMMODITIES, in
// commodity_recipes.go) and strongholds hold as loot (common/lib/strongholds.js).
const (
	ResourceSilicon = "silicon"
	ResourceMetal   = "metal"
	ResourceBiomass = "biomass"
	ResourceMist    = "mist"

	ResourceUtriumBar    = "utrium_bar"
	ResourceLemergiumBar = "lemergium_bar"
	ResourceZynthiumBar  = "zynthium_bar"
	ResourceKeaniumBar   = "keanium_bar"
	ResourceGhodiumMelt  = "ghodium_melt"
	ResourceOxidant      = "oxidant"
	ResourceReductant    = "reductant"
	ResourcePurifier     = "purifier"
	ResourceBattery      = "battery"
	ResourceComposite    = "composite"
	ResourceCrystal      = "crystal"
	ResourceLiquid       = "liquid"

	ResourceWire       = "wire"
	ResourceSwitch     = "switch"
	ResourceTransistor = "transistor"
	ResourceMicrochip  = "microchip"
	ResourceCircuit    = "circuit"
	ResourceDevice     = "device"

	ResourceCell     = "cell"
	ResourcePhlegm   = "phlegm"
	ResourceTissue   = "tissue"
	ResourceMuscle   = "muscle"
	ResourceOrganoid = "organoid"
	ResourceOrganism = "organism"

	ResourceAlloy      = "alloy"
	ResourceTube       = "tube"
	ResourceFixtures   = "fixtures"
	ResourceFrame      = "frame"
	ResourceHydraulics = "hydraulics"
	ResourceMachine    = "machine"

	ResourceCondensate  = "condensate"
	ResourceConcentrate = "concentrate"
	ResourceExtract     = "extract"
	ResourceSpirit      = "spirit"
	ResourceEmanation   = "emanation"
	ResourceEssence     = "essence"
)

// ResourceConstants are the resources the engine knows (RESOURCES_ALL), by
// constant name, as Lua's screeps.RESOURCE has them.
var ResourceConstants = map[string]string{
	"ENERGY":    ResourceEnergy,
	"HYDROGEN":  ResourceHydrogen,
	"OXYGEN":    ResourceOxygen,
	"UTRIUM":    ResourceUtrium,
	"LEMERGIUM": ResourceLemergium,
	"KEANIUM":   ResourceKeanium,
	"ZYNTHIUM":  ResourceZynthium,
	"CATALYST":  ResourceCatalyst,
	// Ghodium and the lab compounds (reactions.go).
	"GHODIUM":                      "G",
	"HYDROXIDE":                    "OH",
	"ZYNTHIUM_KEANITE":             "ZK",
	"UTRIUM_LEMERGITE":             "UL",
	"UTRIUM_HYDRIDE":               "UH",
	"UTRIUM_OXIDE":                 "UO",
	"KEANIUM_HYDRIDE":              "KH",
	"KEANIUM_OXIDE":                "KO",
	"LEMERGIUM_HYDRIDE":            "LH",
	"LEMERGIUM_OXIDE":              "LO",
	"ZYNTHIUM_HYDRIDE":             "ZH",
	"ZYNTHIUM_OXIDE":               "ZO",
	"GHODIUM_HYDRIDE":              "GH",
	"GHODIUM_OXIDE":                "GO",
	"UTRIUM_ACID":                  "UH2O",
	"UTRIUM_ALKALIDE":              "UHO2",
	"KEANIUM_ACID":                 "KH2O",
	"KEANIUM_ALKALIDE":             "KHO2",
	"LEMERGIUM_ACID":               "LH2O",
	"LEMERGIUM_ALKALIDE":           "LHO2",
	"ZYNTHIUM_ACID":                "ZH2O",
	"ZYNTHIUM_ALKALIDE":            "ZHO2",
	"GHODIUM_ACID":                 "GH2O",
	"GHODIUM_ALKALIDE":             "GHO2",
	"CATALYZED_UTRIUM_ACID":        "XUH2O",
	"CATALYZED_UTRIUM_ALKALIDE":    "XUHO2",
	"CATALYZED_KEANIUM_ACID":       "XKH2O",
	"CATALYZED_KEANIUM_ALKALIDE":   "XKHO2",
	"CATALYZED_LEMERGIUM_ACID":     "XLH2O",
	"CATALYZED_LEMERGIUM_ALKALIDE": "XLHO2",
	"CATALYZED_ZYNTHIUM_ACID":      "XZH2O",
	"CATALYZED_ZYNTHIUM_ALKALIDE":  "XZHO2",
	"CATALYZED_GHODIUM_ACID":       "XGH2O",
	"CATALYZED_GHODIUM_ALKALIDE":   "XGHO2",
	"SILICON":                      ResourceSilicon,
	"METAL":                        ResourceMetal,
	"BIOMASS":                      ResourceBiomass,
	"MIST":                         ResourceMist,
	"UTRIUM_BAR":                   ResourceUtriumBar,
	"LEMERGIUM_BAR":                ResourceLemergiumBar,
	"ZYNTHIUM_BAR":                 ResourceZynthiumBar,
	"KEANIUM_BAR":                  ResourceKeaniumBar,
	"GHODIUM_MELT":                 ResourceGhodiumMelt,
	"OXIDANT":                      ResourceOxidant,
	"REDUCTANT":                    ResourceReductant,
	"PURIFIER":                     ResourcePurifier,
	"BATTERY":                      ResourceBattery,
	"COMPOSITE":                    ResourceComposite,
	"CRYSTAL":                      ResourceCrystal,
	"LIQUID":                       ResourceLiquid,
	"WIRE":                         ResourceWire,
	"SWITCH":                       ResourceSwitch,
	"TRANSISTOR":                   ResourceTransistor,
	"MICROCHIP":                    ResourceMicrochip,
	"CIRCUIT":                      ResourceCircuit,
	"DEVICE":                       ResourceDevice,
	"CELL":                         ResourceCell,
	"PHLEGM":                       ResourcePhlegm,
	"TISSUE":                       ResourceTissue,
	"MUSCLE":                       ResourceMuscle,
	"ORGANOID":                     ResourceOrganoid,
	"ORGANISM":                     ResourceOrganism,
	"ALLOY":                        ResourceAlloy,
	"TUBE":                         ResourceTube,
	"FIXTURES":                     ResourceFixtures,
	"FRAME":                        ResourceFrame,
	"HYDRAULICS":                   ResourceHydraulics,
	"MACHINE":                      ResourceMachine,
	"CONDENSATE":                   ResourceCondensate,
	"CONCENTRATE":                  ResourceConcentrate,
	"EXTRACT":                      ResourceExtract,
	"SPIRIT":                       ResourceSpirit,
	"EMANATION":                    ResourceEmanation,
	"ESSENCE":                      ResourceEssence,
	"POWER":                        ResourcePower,
	"OPS":                          ResourceOps,
}

var resourceSet = func() map[string]bool {
	m := make(map[string]bool, len(ResourceConstants))
	for _, r := range ResourceConstants {
		m[r] = true
	}
	return m
}()

// IsResource reports whether res is a resource the engine knows.
func IsResource(res string) bool { return resourceSet[res] }
