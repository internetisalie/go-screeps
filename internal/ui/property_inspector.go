package ui

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// propertyInspector displays a snapshot. The caller owns expansion and key
// priority; the mounted Scroll keeps its offset when only values change.
type propertyInspector struct {
	core.StatelessBase
	title, path, raw string
	first            []string
	open             bool
	toggle           func()
	th               *theme.Theme
}

func (p propertyInspector) Build(ctx core.BuildContext) core.Widget {
	fields := make(map[string]json.RawMessage)
	empty := "No fields"
	if p.raw == "" {
		empty = "No memory entry"
	} else if err := json.Unmarshal([]byte(p.raw), &fields); err != nil {
		// A Lua memory entry can itself be an array or scalar.
		fields = map[string]json.RawMessage{"(value)": json.RawMessage(p.raw)}
	}
	style := p.th.Text.Caption.WithSize(10.5).WithMaxLines(1)
	arrow := "▸"
	if p.open {
		arrow = "▾"
	}
	count := fmt.Sprintf("%d fields", len(fields))
	if len(fields) == 1 {
		count = "1 field"
	}
	header := []core.Widget{basic.Expanded{Child: overlay.Tooltip{Message: p.path, Child: interact.GestureDetector{OnTap: p.toggle, Child: basic.Row{Spacing: 6, Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Expanded{Child: basic.Text{Content: arrow + " " + p.title, Style: style.WithColor(colTextBright)}}, basic.Text{Content: count, Style: style.WithColor(colTextMuted)},
	}}}}}}
	if p.open && p.raw != "" {
		header = append(header, overlay.Tooltip{Message: "Copy JSON", Child: control.Button{
			Label: "Copy JSON", Icon: icons.Copy(), HideLabel: true,
			Style: control.ButtonQuiet, Size: control.ButtonSmall,
			OnPress: func() { ctx.Host().SetClipboardText(p.raw) },
		}})
	}
	children := []core.Widget{basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: header}}
	if p.open {
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		rank := func(k string) int {
			for i, first := range p.first {
				if k == first {
					return i
				}
			}
			return len(p.first)
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := rank(keys[i]), rank(keys[j])
			if a != b {
				return a < b
			}
			return keys[i] < keys[j]
		})
		const rowHeight = 18
		var rows []core.Widget
		for _, k := range keys {
			value := string(fields[k])
			if len(value) > 0 && value[0] == '"' {
				var decoded string
				if json.Unmarshal(fields[k], &decoded) == nil && decoded != "" {
					value = decoded
				}
			}
			rows = append(rows, basic.SizedBox{Height: rowHeight, Child: basic.Row{Spacing: 6, Cross: layout.CrossCenter, Children: []core.Widget{
				basic.SizedBox{Width: 92, Child: overlay.Tooltip{Message: k, Child: basic.Text{Content: k, Style: style.WithColor(colTextMuted)}}},
				basic.Expanded{Child: overlay.Tooltip{Message: value, Child: basic.Text{Content: value, Style: style.WithColor(colTextBright)}}},
			}}})
		}
		if len(rows) == 0 {
			rows = append(rows, basic.Text{Content: empty, Style: style.WithColor(colTextMuted)})
		}
		children = append(children, basic.SizedBox{Height: 5 * rowHeight, Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: rows}}})
	}
	return basic.Container{Color: geom.Hex(0x0b111b), Padding: geom.All(8), Radius: 6, Border: paint.Stroke{Width: 1, Color: colBorderDim}, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: children}}
}
