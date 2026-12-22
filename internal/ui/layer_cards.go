package ui

import (
	"go-screeps/internal/engine"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// The layers with a card in the right column, by key.
const (
	cardTowerDPS = "towerdps"
	cardReach    = "reach"
	cardTraffic  = "traffic"
	cardEnergy   = "energy"
	cardLabs     = "labs"
	cardFactory  = "factory"
)

// layerCard is a lit layer's card in the right column: a header that names
// the layer and, folded, sums it up, and a body shown only while it is open.
// One card is open at a time, so the column has a fixed worst case: the open
// card, a header for each other lit layer, and the selection card.
type layerCard struct {
	key, title, summary string
	icon                *paint.Path
	body                core.Widget
	// trailing sits in the header of the open card, before its caret: a control of its own.
	trailing core.Widget
}

// layerCards are the lit layers' cards, in the toolbar's order.
func (s *worldPaneState) layerCards(th *theme.Theme, reach *roomReach) []layerCard {
	var cards []layerCard
	if s.painter.ShowTowerDPS {
		cards = append(cards, layerCard{key: cardTowerDPS, icon: icons.Glyph("towerdps"), title: "Tower DPS", summary: "600 – 150 per tick", body: towerLegend{}})
	}
	if reach != nil {
		cards = append(cards, layerCard{key: cardReach, icon: icons.Glyph("reach"), title: "Reach", summary: reachSummary(reach), body: reachLegend(th, reach)})
	}
	if traffic := s.paintLayers(th); traffic != nil {
		cards = append(cards, layerCard{key: cardTraffic, icon: icons.Glyph("traffic"), title: "Traffic", summary: trafficSummary(&s.layers), body: traffic})
	}
	if ledger := s.energyLayer(th); ledger != nil {
		cards = append(cards, layerCard{
			key: cardEnergy, icon: icons.Glyph("resources"), title: "Resources · " + s.snap.Room,
			summary: energySummary(s.layers.energyData, s.layers.resource()), body: ledger, trailing: s.resourcePicker(th),
		})
	}
	if s.layers.labs {
		p := pipelinesOf(s.snap.Objects, s.snap.GameTime)
		cards = append(cards, layerCard{key: cardLabs, icon: icons.Glyph("flask"), title: "Labs · " + s.snap.Room, summary: labSummary(p), body: labPipelineCard{room: s.snap.Room, p: p, th: th}})
	}
	if s.layers.factory {
		var deals []engine.Transaction
		if runner := s.session.localRunner; runner != nil {
			deals = runner.World().MarketDeals(engine.TransactionHistoryMax)
		}
		target := ""
		for _, o := range s.snap.Objects {
			if o.Type == "factory" {
				target = s.factoryChain(o)
			}
		}
		p := factoryPipelineOf(s.snap.Objects, s.snap.GameTime, target, deals)
		cards = append(cards, layerCard{key: cardFactory, icon: icons.Glyph("factory"), title: "Factory · " + s.snap.Room, summary: factorySummary(p), body: factoryPipelineCard{room: s.snap.Room, p: p, th: th}})
	}
	return cards
}

// toggleLayer flips a layer's switch and returns it: a layer turned on opens
// its card, and one turned off closes it if it was open.
func (s *worldPaneState) toggleLayer(on bool, key string) bool {
	switch {
	case !on:
		s.openCard = key
	case s.openCard == key:
		s.openCard = ""
	}
	return !on
}

// layerCardWidget is the card, open or folded. Its header opens it, closing
// the one that was open, or folds it.
func (s *worldPaneState) layerCardWidget(th *theme.Theme, c layerCard, open bool) core.Widget {
	sty := styleOf(th)
	caption := th.Text.Caption
	label, caret := "Open the "+c.title+" card", "▸"
	if open {
		label, caret = "Fold the "+c.title+" card", "▾"
	}
	header := []core.Widget{
		basic.Icon{Path: c.icon, Size: 14, Color: sty.Text.Secondary},
		basic.Text{Content: c.title, Style: caption.WithWeight(600).WithColor(sty.Text.Primary).WithMaxLines(1)},
	}
	summary := ""
	if !open {
		summary = c.summary
	}
	header = append(header, basic.Expanded{Child: basic.Align{Alignment: layout.AlignCenterRight, Child: basic.Text{Content: summary, Style: widgets.MutedStyle(th).WithMaxLines(1)}}})
	if open && c.trailing != nil {
		header = append(header, c.trailing)
	}
	header = append(header, basic.Text{Content: caret, Style: caption.WithColor(sty.Text.Secondary)})
	toggle := interact.Pressable{Label: label, OnPress: func() {
		s.update(func() {
			if open {
				s.openCard = ""
			} else {
				s.openCard = c.key
			}
		})
		s.persist()
	}, Child: basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space6, Children: header}}
	rows := []core.Widget{toggle}
	if open {
		// The body scrolls under the header when the column is short; the
		// inset keeps the scroll bar off its right-hand figures.
		body := basic.Padding{Insets: geom.Insets{Right: theme.Space8}, Child: c.body}
		rows = append(rows, basic.Flexible{Child: basic.Scroll{Fit: true, Controller: &s.layerScroll, Child: body}})
	}
	return basic.SizedBox{Width: viewportCardWidth, Child: widgets.Box(th, sty.Surface.Panel, sty.Surface.Border, basic.Column{
		Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space8, Children: rows,
	})}
}

// rightColumn is the viewport's right edge: the lit layers' cards from the
// top, and the selection card at the bottom, shown whole. When they do not
// fit, the open layer card's body scrolls in what is left.
func (s *worldPaneState) rightColumn(th *theme.Theme, cards []layerCard, selection core.Widget) core.Widget {
	var stack []core.Widget
	for _, c := range cards {
		if c.key == s.openCard {
			stack = append(stack, basic.Flexible{Child: s.layerCardWidget(th, c, true)})
			continue
		}
		stack = append(stack, s.layerCardWidget(th, c, false))
	}
	var column []core.Widget
	main := layout.MainEnd
	if len(stack) > 0 {
		column = append(column, basic.Flexible{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossEnd, Spacing: theme.Space8, Children: stack}})
		main = layout.MainSpaceBetween
	}
	if selection != nil {
		column = append(column, selection)
	}
	if len(column) == 0 {
		return nil
	}
	return viewportCorner(layout.AlignTopRight, basic.Column{Main: main, Cross: layout.CrossEnd, Spacing: theme.Space8, Children: column})
}
