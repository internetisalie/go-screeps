package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/screeps"
)

// RoomVisual (game/visual.js).

// initVisualMT registers RoomVisual's methods.
func (vm *BotVM) initVisualMT() {
	vm.visualMT = vm.methodTable(map[string]methodSpec{
		"circle": {vm.visualCircle, 4},
		"line":   {vm.visualLine, 6},
		"rect":   {vm.visualRect, 6},
		"poly":   {vm.visualPoly, 3},
		"text":   {vm.visualText, 5},
	})
}

func (vm *BotVM) visualRoomNameOf(self *rt.Table) (string, bool) {
	if rn, ok := vm.visualMeta[self]; ok && vm.visibleRooms[rn] {
		return rn, true
	}
	return "", false
}

func (vm *BotVM) addVisualIfAllowed(roomName string, op screeps.VisualOp) {
	if vm.world == nil || !vm.visibleRooms[roomName] || vm.visualCount >= maxVisualsPerTick {
		return
	}
	vm.visualCount++
	vm.world.AddVisual(roomName, op)
}

func parseVisualStyle(styleVal rt.Value) (radius float32, fill, col string, opac, sw float32) {
	opac = 0.5
	sw = 0.1
	tbl, ok := styleVal.TryTable()
	if !ok {
		return
	}
	if v, ok := asFloat(tblGet(tbl, "radius")); ok {
		radius = float32(v)
	}
	if v, ok := tblGet(tbl, "fill").TryString(); ok {
		fill = v
	}
	if v, ok := tblGet(tbl, "stroke").TryString(); ok {
		col = v
	}
	if v, ok := tblGet(tbl, "color").TryString(); ok && col == "" {
		col = v
	}
	if v, ok := asFloat(tblGet(tbl, "opacity")); ok {
		opac = float32(v)
	}
	if v, ok := asFloat(tblGet(tbl, "strokeWidth")); ok {
		sw = float32(v)
	} else if v, ok := asFloat(tblGet(tbl, "width")); ok {
		sw = float32(v)
	}
	return
}

func (vm *BotVM) visualCircle(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	var x, y float32
	var styleVal rt.Value
	if argAt(c, 1).Type() == rt.TableType {
		px, py, _, _ := extractPos(argAt(c, 1))
		x, y = float32(px), float32(py)
		styleVal = argAt(c, 2)
	} else {
		xf, err := checkFloat(c, 1)
		if err != nil {
			return nil, err
		}
		yf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		x, y = float32(xf), float32(yf)
		styleVal = argAt(c, 3)
	}
	r, fill, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "c", X: x, Y: y, R: r, Fill: fill, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualLine(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	var x1, y1, x2, y2 float32
	var styleVal rt.Value
	if argAt(c, 1).Type() == rt.TableType {
		px1, py1, _, _ := extractPos(argAt(c, 1))
		px2, py2, _, _ := extractPos(argAt(c, 2))
		x1, y1, x2, y2 = float32(px1), float32(py1), float32(px2), float32(py2)
		styleVal = argAt(c, 3)
	} else {
		f1, err := checkFloat(c, 1)
		if err != nil {
			return nil, err
		}
		f2, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		f3, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		f4, err := checkFloat(c, 4)
		if err != nil {
			return nil, err
		}
		x1, y1, x2, y2 = float32(f1), float32(f2), float32(f3), float32(f4)
		styleVal = argAt(c, 5)
	}
	_, _, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "l", X: x1, Y: y1, X2: x2, Y2: y2, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualRect(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	var x, y, w, h float32
	var styleVal rt.Value
	if argAt(c, 1).Type() == rt.TableType {
		px, py, _, _ := extractPos(argAt(c, 1))
		x, y = float32(px), float32(py)
		wf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		hf, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		w, h = float32(wf), float32(hf)
		styleVal = argAt(c, 4)
	} else {
		xf, err := checkFloat(c, 1)
		if err != nil {
			return nil, err
		}
		yf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		wf, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		hf, err := checkFloat(c, 4)
		if err != nil {
			return nil, err
		}
		x, y, w, h = float32(xf), float32(yf), float32(wf), float32(hf)
		styleVal = argAt(c, 5)
	}
	_, fill, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "r", X: x, Y: y, W: w, H: h, Fill: fill, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualPoly(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	ptsTbl, err := checkTable(c, 1)
	if err != nil {
		return nil, err
	}
	styleVal := argAt(c, 2)
	n := min(int(ptsTbl.Len()), maxVisualPolyPoints)
	pts := make([][2]float32, 0, n)
	for i := 1; i <= n; i++ {
		item := tblGetInt(ptsTbl, i)
		if pair, ok := item.TryTable(); ok {
			if px, py, _, ok2 := extractPos(item); ok2 {
				pts = append(pts, [2]float32{float32(px), float32(py)})
			} else if xv, okX := asFloat(tblGetInt(pair, 1)); okX {
				if yv, okY := asFloat(tblGetInt(pair, 2)); okY {
					pts = append(pts, [2]float32{float32(xv), float32(yv)})
				}
			}
		}
	}
	_, fill, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "p", Pts: pts, Fill: fill, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualText(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	text, err := checkString(c, 1)
	if err != nil {
		return nil, err
	}
	if len(text) > maxLogLineLen {
		text = text[:maxLogLineLen]
	}
	var x, y float32
	var styleVal rt.Value
	if argAt(c, 2).Type() == rt.TableType {
		px, py, _, _ := extractPos(argAt(c, 2))
		x, y = float32(px), float32(py)
		styleVal = argAt(c, 3)
	} else {
		xf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		yf, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		x, y = float32(xf), float32(yf)
		styleVal = argAt(c, 4)
	}
	_, _, col, opac, _ := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "t", Text: text, X: x, Y: y, Col: col, Opac: opac,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}
