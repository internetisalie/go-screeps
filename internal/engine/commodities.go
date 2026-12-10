package engine

// Deposit, commodity and bar resources. This engine has no factories or deposits; they exist
// as the loot strongholds hold (common/lib/strongholds.js).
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
	"ENERGY":        ResourceEnergy,
	"HYDROGEN":      ResourceHydrogen,
	"OXYGEN":        ResourceOxygen,
	"UTRIUM":        ResourceUtrium,
	"LEMERGIUM":     ResourceLemergium,
	"KEANIUM":       ResourceKeanium,
	"ZYNTHIUM":      ResourceZynthium,
	"CATALYST":      ResourceCatalyst,
	"SILICON":       ResourceSilicon,
	"METAL":         ResourceMetal,
	"BIOMASS":       ResourceBiomass,
	"MIST":          ResourceMist,
	"UTRIUM_BAR":    ResourceUtriumBar,
	"LEMERGIUM_BAR": ResourceLemergiumBar,
	"ZYNTHIUM_BAR":  ResourceZynthiumBar,
	"KEANIUM_BAR":   ResourceKeaniumBar,
	"GHODIUM_MELT":  ResourceGhodiumMelt,
	"OXIDANT":       ResourceOxidant,
	"REDUCTANT":     ResourceReductant,
	"PURIFIER":      ResourcePurifier,
	"BATTERY":       ResourceBattery,
	"COMPOSITE":     ResourceComposite,
	"CRYSTAL":       ResourceCrystal,
	"LIQUID":        ResourceLiquid,
	"WIRE":          ResourceWire,
	"SWITCH":        ResourceSwitch,
	"TRANSISTOR":    ResourceTransistor,
	"MICROCHIP":     ResourceMicrochip,
	"CIRCUIT":       ResourceCircuit,
	"DEVICE":        ResourceDevice,
	"CELL":          ResourceCell,
	"PHLEGM":        ResourcePhlegm,
	"TISSUE":        ResourceTissue,
	"MUSCLE":        ResourceMuscle,
	"ORGANOID":      ResourceOrganoid,
	"ORGANISM":      ResourceOrganism,
	"ALLOY":         ResourceAlloy,
	"TUBE":          ResourceTube,
	"FIXTURES":      ResourceFixtures,
	"FRAME":         ResourceFrame,
	"HYDRAULICS":    ResourceHydraulics,
	"MACHINE":       ResourceMachine,
	"CONDENSATE":    ResourceCondensate,
	"CONCENTRATE":   ResourceConcentrate,
	"EXTRACT":       ResourceExtract,
	"SPIRIT":        ResourceSpirit,
	"EMANATION":     ResourceEmanation,
	"ESSENCE":       ResourceEssence,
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
