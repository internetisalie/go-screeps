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
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// propertyInspector displays a snapshot. The caller owns expansion and key
// priority; the mounted Scroll keeps its offset when only values change.
type propertyInspector struct {
	core.StatelessBase
	title, path, raw string
	leading          core.Widget
	first            []string
	open             bool
	toggle           func()
	th               *theme.Theme
}

func (p propertyInspector) Build(ctx core.BuildContext) core.Widget {
	data := describeProperties(p.raw, p.first, p.open)
	children := []core.Widget{p.header(ctx, len(data.fields))}
	if p.open {
		children = append(children, p.fieldList(data))
	}
	return basic.Container{Color: styleOf(p.th).Surface.Properties, Padding: geom.All(8), Radius: 6, Border: paint.Stroke{Width: 1, Color: styleOf(p.th).Surface.Border}, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: children}}
}

func (p propertyInspector) header(ctx core.BuildContext, n int) core.Widget {
	sty := styleOf(p.th)
	style := p.th.Text.Caption.WithSize(10.5).WithMaxLines(1)
	count := fmt.Sprintf("%d fields", n)
	if n == 1 {
		count = "1 field"
	}
	header := []core.Widget{basic.Expanded{Child: overlay.Tooltip{Message: p.path, Child: disclosureHeader{
		title: p.title, leading: p.leading, expanded: p.open, toggle: p.toggle, style: style.WithColor(sty.Text.Primary), trailing: basic.Text{Content: count, Style: style.WithColor(sty.Text.Secondary)},
	}}}}
	if p.open && p.raw != "" {
		header = append(header, overlay.Tooltip{Message: "Copy JSON", Child: control.Button{
			Label: "Copy JSON", Icon: icons.Copy(), HideLabel: true,
			Style: control.ButtonQuiet, Size: control.ButtonSmall,
			OnPress: func() { ctx.Host().SetClipboardText(p.raw) },
		}})
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space8, Children: header}
}

type (
	property         struct{ key, value string }
	propertySnapshot struct {
		fields  map[string]json.RawMessage
		ordered []property
		empty   string
	}
)

func describeProperties(raw string, first []string, expanded bool) propertySnapshot {
	fields := make(map[string]json.RawMessage)
	empty := "No fields"
	if raw == "" {
		empty = "No memory entry"
	} else if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		// A Lua memory entry can itself be an array or scalar.
		fields = map[string]json.RawMessage{"(value)": json.RawMessage(raw)}
	}
	data := propertySnapshot{fields: fields, empty: empty}
	if !expanded {
		return data
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	rank := func(k string) int {
		for i, first := range first {
			if k == first {
				return i
			}
		}
		return len(first)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := rank(keys[i]), rank(keys[j])
		if a != b {
			return a < b
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		value := string(fields[k])
		if len(value) > 0 && value[0] == '"' {
			var decoded string
			if json.Unmarshal(fields[k], &decoded) == nil && decoded != "" {
				value = decoded
			}
		}
		data.ordered = append(data.ordered, property{k, value})
	}
	return data
}

const propertyRowHeight = 18

func (p propertyInspector) fieldList(data propertySnapshot) core.Widget {
	var rows []core.Widget
	for _, item := range data.ordered {
		rows = append(rows, propertyRow{item: item})
	}
	if len(rows) == 0 {
		rows = append(rows, basic.Text{Content: data.empty, Style: p.th.Text.Caption.WithSize(10.5).WithColor(styleOf(p.th).Text.Secondary)})
	}
	content := basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: rows}
	return basic.SizedBox{Height: 5 * propertyRowHeight, Child: basic.Scroll{Child: content}}
}

type propertyRow struct {
	core.StatelessBase
	item property
}

func (r propertyRow) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	style := th.Text.Caption.WithSize(10.5).WithMaxLines(1)
	cell := func(s string, col geom.Color) core.Widget {
		return overlay.Tooltip{Message: s, Child: basic.Text{Content: s, Style: style.WithColor(col)}}
	}
	key := basic.SizedBox{Width: 92, Child: cell(r.item.key, sty.Text.Secondary)}
	value := basic.Expanded{Child: cell(r.item.value, sty.Text.Primary)}
	return basic.SizedBox{Height: propertyRowHeight, Child: basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space6, Children: []core.Widget{key, value}}}
}
