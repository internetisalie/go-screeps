package ui

import (
	"slices"
	"unicode"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/ui/icons"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
)

// depositChain is the deposit resource each deposit commodity is made from, the deposit
// resources themselves included: wire's is silicon.
var depositChain = func() map[string]string {
	out := map[string]string{}
	for _, d := range engine.DepositTypes {
		out[d] = d
	}
	products := make([]string, 0, len(engine.Commodities))
	for p := range engine.Commodities {
		products = append(products, p)
	}
	slices.Sort(products)
	for changed := true; changed; {
		changed = false
		for _, p := range products {
			if out[p] != "" {
				continue
			}
			for _, c := range sortedComponents(p) {
				if d := out[c]; d != "" {
					out[p], changed = d, true
					break
				}
			}
		}
	}
	return out
}()

func sortedComponents(product string) []string {
	var out []string
	for c := range engine.Commodities[product].Components {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

// barMineral is the mineral a bar compresses, "" when res is not a bar: utrium_bar's is U,
// ghodium_melt's G, oxidant's O.
func barMineral(res string) string {
	if len(res) == 1 {
		return ""
	}
	for c := range engine.Commodities[res].Components {
		if len(c) == 1 { // a one-letter resource is a mineral
			return c
		}
	}
	return ""
}

// resourceInk is res's colour wherever the viewer shows a resource: the style's own for energy,
// the base minerals and the deposit resources; a deposit commodity's deposit's; a bar's
// mineral's; and a compound's as the labs' drums show it.
func resourceInk(th *theme.Theme, res string) geom.Color {
	return resourceInkOf(styleOf(th), res)
}

// resourceInkOf is resourceInk in a style: the world painter's, which has no theme.
func resourceInkOf(sty *viewerStyle, res string) geom.Color {
	if c, ok := sty.Market.Resource[res]; ok {
		return c
	}
	if d := depositChain[res]; d != "" {
		return sty.ResourceColor(d)
	}
	if m := barMineral(res); m != "" {
		return resourceInkOf(sty, m)
	}
	if res != "" && unicode.IsUpper(rune(res[0])) {
		return iso.MineralColor(res)
	}
	return sty.Market.Other
}

// resourceIcon is res's icon, when it has one: the deposit resources and the commodities
// drawn so far, and one bar for every compressed mineral.
func resourceIcon(res string) (*paint.Path, bool) {
	if barMineral(res) != "" {
		return icons.Resource("bar")
	}
	return icons.Resource(res)
}
