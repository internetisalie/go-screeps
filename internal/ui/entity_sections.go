package ui

import (
	"fmt"
	"strings"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// Sections contribute rows to the same column, preserving its spacing and
// omitting absent capabilities without leaving empty widget slots.
type entityHeader struct {
	obj      screeps.RoomObject
	users    map[string]string
	trailing core.Widget
	th       *theme.Theme
}

func (h entityHeader) build() core.Widget {
	obj, users, trailing, th := h.obj, h.users, h.trailing, h.th
	headerIcon := entityIconBadge(obj, 26, 16)
	if headerIcon == nil {
		headerIcon = basic.Container{
			Color:   theme.ExtensionOr(th, defaultBadgePalette).color(obj.Type),
			Padding: geom.Symmetric(6, 2),
			Radius:  th.Radius.Control,
			Child: basic.Text{
				Content: strings.ToUpper(obj.Type),
				Style:   th.Text.Caption.WithColor(geom.Hex(0x0f1216)),
			},
		}
	}
	headerRowChildren := []core.Widget{
		headerIcon,
		basic.Expanded{
			Child: basic.Column{
				Size:    layout.MainMin,
				Cross:   layout.CrossStart,
				Spacing: 1,
				Children: []core.Widget{
					basic.Text{
						Content: func() string {
							if obj.Name != "" {
								return obj.Name
							}
							return obj.ID
						}(),
						Style: th.Text.Body.WithWeight(600).WithColor(th.Color.Ink),
					},
					basic.Text{
						Content: obj.Type,
						Style:   th.Text.Caption.WithSize(10).WithColor(th.Color.Ink2),
					},
				},
			},
		},
	}
	if obj.User != "" {
		owner := obj.User
		if u, ok := users[obj.User]; ok {
			owner = u
		}
		headerRowChildren = append(headerRowChildren, basic.Container{
			Color:   geom.Hex(0x111c2b),
			Padding: geom.Symmetric(7, 3),
			Radius:  5,
			Border:  paint.Stroke{Width: 1, Color: geom.Hex(0x2a3f5c)},
			Child: basic.Text{
				Content: owner,
				Style:   th.Text.Caption.WithSize(10.5).WithColor(geom.Hex(0xe2e8f0)),
			},
		})
	}
	if trailing != nil {
		headerRowChildren = append(headerRowChildren, trailing)
	}
	return basic.Row{
		Cross:    layout.CrossCenter,
		Spacing:  6,
		Children: headerRowChildren,
	}
}

type controllerSection struct {
	ctrl  *controllerDetails
	users map[string]string
	th    *theme.Theme
}

func (c controllerSection) rows() []core.Widget {
	ctrl, users, th := c.ctrl, c.users, c.th
	var rows []core.Widget
	if p, pt := ctrl.progress, ctrl.progressTotal; pt > 0 {
		rows = append(rows, stacked.gauge("Progress", fmt.Sprintf("%d / %d", p, pt), p, pt, geom.Hex(0x26a69a), th))
	}
	if ctrl.downgrade != nil {
		rem := *ctrl.downgrade
		rows = append(rows, stacked.gauge("Downgrade", fmt.Sprintf("%d ticks", rem), rem, 20000, geom.Hex(0x78909c), th))
	}
	if rem := ctrl.safeMode; rem > 0 {
		rows = append(rows, stacked.gauge("Safe Mode", fmt.Sprintf("%d ticks", rem), rem, 20000, geom.Hex(0x66bb6a), th))
	} else if ctrl.safeModeAvailable != nil {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("Safe Mode Available: %d", *ctrl.safeModeAvailable),
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}
	if rem := ctrl.reserved; rem > 0 {
		resOwner := ctrl.reservationUser
		if u := users[resOwner]; u != "" {
			resOwner = u
		}
		rows = append(rows, stacked.gauge(fmt.Sprintf("Reserved (%s)", resOwner), fmt.Sprintf("%d ticks", rem), rem, 5000, geom.Hex(0x26c6da), th))
	}
	if ctrl.upgradeBlocked > 0 {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("Upgrade Blocked: %d ticks", ctrl.upgradeBlocked),
			Style:   th.Text.Caption.WithColor(geom.Hex(0xff5252)),
		})
	}
	return rows
}

type storeSection struct {
	store *storeDetails
	mode  gaugeLayout
	th    *theme.Theme
}

func (s storeSection) rows() []core.Widget {
	st, th := s.store, s.th
	used, cap, detail := st.used, st.capacity, st.contents
	value := fmt.Sprint(used)
	if cap > 0 {
		value = fmt.Sprintf("%d / %d", used, cap)
	}
	return []core.Widget{s.mode.gauge("Store", value, used, cap, geom.Hex(0xffe082), th), overlay.Tooltip{Message: detail, Child: basic.Text{Content: detail, Style: th.Text.Caption.WithColor(colTextMuted).WithMaxLines(1)}}}
}

type creepActivitySection struct {
	creep  *creepDetails
	action string
	memory core.Widget
	th     *theme.Theme
}

func (c creepActivitySection) rows() []core.Widget {
	var rows []core.Widget
	th := c.th
	if len(c.creep.body) > 0 {
		rows = append(rows, inspectorSection(bodyPartsGraph(c.creep.body, c.creep.ttl, th)))
	}
	act := c.action
	if act == "" {
		act = "No action logged"
	}
	actVal := strings.TrimPrefix(act, "Action: ")
	rows = append(rows, inspectorSection(basic.Row{
		Size:    layout.MainMin,
		Cross:   layout.CrossCenter,
		Spacing: 5,
		Children: []core.Widget{
			basic.SizedBox{
				Width:  14,
				Height: 14,
				Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: sbIconTarget, color: colCyan}},
			},
			basic.Text{
				Content: "Action:",
				Style:   th.Text.Caption.WithColor(colTextMuted),
			},
			basic.Expanded{
				Child: basic.Text{
					Content: actVal,
					Style:   th.Text.Caption.WithColor(colCyan).WithMaxLines(1),
				},
			},
		},
	}))
	if c.memory != nil {
		rows = append(rows, inspectorSection(c.memory))
	}
	return rows
}
