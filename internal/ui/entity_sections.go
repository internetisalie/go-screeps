package ui

import (
	"fmt"
	"strings"

	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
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
	sty := styleOf(h.th)
	obj, users, trailing, th := h.obj, h.users, h.trailing, h.th
	const iconSize = 26
	headerIcon := entityIconBadge(th, obj, iconSize, theme.Space16)
	if headerIcon == nil {
		headerIcon = basic.Container{
			Color:   theme.ExtensionOr(th, defaultBadgePalette).color(obj.Type),
			Padding: geom.Symmetric(6, 2),
			Radius:  th.Radius.Control,
			Child: basic.Text{
				Content: strings.ToUpper(obj.Type),
				Style:   th.Text.Caption.WithColor(sty.BadgeFallback.Ink),
			},
		}
	}
	name := obj.Name
	if name == "" {
		name = obj.ID
	}
	title := []core.Widget{headerIcon, basic.Expanded{Child: basic.Text{Content: name, Style: th.Text.Body.WithWeight(600).WithColor(th.Color.Ink)}}}
	if trailing != nil {
		title = append(title, trailing)
	}
	caption := widgets.MutedStyle(th).WithSize(10.5)
	metadata := []core.Widget{
		basic.SizedBox{Width: iconSize},
		basic.Expanded{Child: basic.Text{Content: obj.Type, Style: caption}},
	}
	if obj.User != "" {
		owner := obj.User
		if u, ok := users[obj.User]; ok {
			owner = u
		}
		metadata = append(metadata, basic.Text{
			Content: owner,
			Style:   caption,
		})
	}
	return basic.Column{
		Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space4,
		Children: []core.Widget{
			basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space6, Children: title},
			basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space6, Children: metadata},
		},
	}
}

type controllerSection struct {
	ctrl  *controllerDetails
	users map[string]string
	th    *theme.Theme
}

func (c controllerSection) rows() []core.Widget {
	sty := styleOf(c.th)
	ctrl, users, th := c.ctrl, c.users, c.th
	var rows []core.Widget
	if p, pt := ctrl.progress, ctrl.progressTotal; pt > 0 {
		rows = append(rows, stacked.gauge("Progress", fmt.Sprintf("%d / %d", p, pt), p, pt, sty.Gauge.Progress, th))
	}
	if ctrl.downgrade != nil {
		rem := *ctrl.downgrade
		rows = append(rows, stacked.gauge("Downgrade", fmt.Sprintf("%d ticks", rem), rem, 20000, sty.Gauge.Downgrade, th))
	}
	if rem := ctrl.safeMode; rem > 0 {
		rows = append(rows, stacked.gauge("Safe Mode", fmt.Sprintf("%d ticks", rem), rem, 20000, sty.Gauge.SafeMode, th))
	} else if ctrl.safeModeAvailable != nil {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("Safe Mode Available: %d", *ctrl.safeModeAvailable),
			Style:   widgets.MutedStyle(th),
		})
	}
	if rem := ctrl.safeModeCooldown; rem > 0 {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("Safe Mode Cooldown: %d ticks", rem),
			Style:   widgets.MutedStyle(th),
		})
	}
	if rem := ctrl.reserved; rem > 0 {
		resOwner := ctrl.reservationUser
		if u := users[resOwner]; u != "" {
			resOwner = u
		}
		rows = append(rows, stacked.gauge(fmt.Sprintf("Reserved (%s)", resOwner), fmt.Sprintf("%d ticks", rem), rem, 5000, sty.Gauge.Reservation, th))
	}
	if ctrl.upgradeBlocked > 0 {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("Upgrade Blocked: %d ticks", ctrl.upgradeBlocked),
			Style:   th.Text.Caption.WithColor(sty.Status.Danger),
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
	sty := styleOf(s.th)
	st, th := s.store, s.th
	used, cap, detail := st.used, st.capacity, st.contents
	if s.mode == compact {
		energy := fmt.Sprint(st.energy)
		if cap > 0 {
			energy = fmt.Sprintf("%d / %d", st.energy, cap)
		}
		return []core.Widget{overlay.Tooltip{
			Message: fmt.Sprintf("Store: %d used • %s", used, detail),
			Child:   s.mode.gauge("Energy", energy, st.energy, cap, sty.Gauge.Energy, th),
		}}
	}
	value := fmt.Sprint(used)
	if cap > 0 {
		value = fmt.Sprintf("%d / %d", used, cap)
	}
	gauge := s.mode.gauge("Store", value, used, cap, sty.Gauge.Store, th)
	if len(st.items) > 1 {
		return []core.Widget{gauge, s.grid()}
	}
	return []core.Widget{gauge, overlay.Tooltip{Message: detail, Child: basic.Text{Content: detail, Style: widgets.MutedStyle(th).WithMaxLines(1)}}}
}

// grid is every resource in the store, two to a row, its symbol in the resource's colour.
func (s storeSection) grid() core.Widget {
	sty, th := styleOf(s.th), s.th
	cell := func(it storeItem) core.Widget {
		ink := sty.ResourceColor(it.resource)
		return basic.Container{Radius: 4, Padding: geom.Symmetric(6, 2), Border: paint.Stroke{Width: 1, Color: theme.Over(sty.Surface.Card, ink, .45)}, Child: basic.Row{
			Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
				basic.Expanded{Child: basic.Text{Content: it.resource, Style: th.Text.Caption.WithWeight(600).WithColor(ink).WithMaxLines(1)}},
				basic.Text{Content: groupDigits(float64(it.amount)), Style: th.Text.Caption},
			},
		}}
	}
	items := s.store.items
	rows := make([]core.Widget, 0, (len(items)+1)/2)
	for i := 0; i < len(items); i += 2 {
		right := core.Widget(basic.SizedBox{})
		if i+1 < len(items) {
			right = cell(items[i+1])
		}
		rows = append(rows, basic.Row{Spacing: 4, Children: []core.Widget{basic.Expanded{Child: cell(items[i])}, basic.Expanded{Child: right}}})
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: rows}
}

type creepActivitySection struct {
	creep      *creepDetails
	action     string
	assignment *creepAssignment
	th         *theme.Theme
}

func (c creepActivitySection) rows() []core.Widget {
	sty := styleOf(c.th)
	var rows []core.Widget
	th := c.th
	if len(c.creep.body) > 0 {
		rows = append(rows, inspectorSection(bodyPartsGraph(c.creep.body, c.creep.ttl, th)))
	}
	if a := c.assignment; a != nil {
		if a.role != "" {
			rows = append(rows, labelledLine(th, "Role:", a.role, th.Color.Ink))
		}
		if a.task != "" {
			rows = append(rows, labelledLine(th, "Task:", a.task, th.Color.Ink))
		}
	}
	act := c.action
	if act == "" {
		act = "Idle"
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
				Child:  control.CustomPaint{Painter: iconPainter{path: icons.Glyph("target"), color: sty.Status.Accent}},
			},
			widgets.Muted(th, "Action:"),
			basic.Expanded{
				Child: basic.Text{
					Content: actVal,
					Style:   th.Text.Caption.WithColor(sty.Status.Accent).WithMaxLines(1),
				},
			},
		},
	}))
	return rows
}

// labelledLine is a muted label and a one-line value.
func labelledLine(th *theme.Theme, label, value string, color geom.Color) core.Widget {
	return basic.Row{
		Size:    layout.MainMin,
		Cross:   layout.CrossCenter,
		Spacing: 5,
		Children: []core.Widget{
			widgets.Muted(th, label),
			basic.Expanded{Child: overlay.Tooltip{Message: value, Child: basic.Text{
				Content: value,
				Style:   th.Text.Caption.WithColor(color).WithMaxLines(1),
			}}},
		},
	}
}
