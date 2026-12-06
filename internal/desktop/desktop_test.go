package desktop

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecValue(t *testing.T) {
	tests := []struct {
		name, path, want string
	}{
		{"plain", "/usr/bin/go-screeps", `"/usr/bin/go-screeps"`},
		{"space", "/opt/go screeps/run", `"/opt/go screeps/run"`},
		{"double quote", `/a"b`, `"/a\\"b"`},
		{"dollar", `/a$b`, `"/a\\$b"`},
		{"backtick", "/a`b", "\"/a\\\\`b\""},
		{"percent", `/a%b`, `"/a%%b"`},
		{"backslash", `/a\b`, `"/a\\\\b"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := execValue(tt.path); got != tt.want {
				t.Errorf("execValue(%q) = %s, want %s", tt.path, got, tt.want)
			}
		})
	}
}

func TestEntry_RefusesLineBreakInPath(t *testing.T) {
	if _, err := Entry("/a\nb", "/icon.png"); err == nil {
		t.Fatal("a path with a line break was written into the desktop file")
	}
}

func TestPathsFor(t *testing.T) {
	tests := []struct {
		name    string
		environ []string
		dir     string
		ok      bool
	}{
		{"data home", []string{"HOME=/h", "XDG_DATA_HOME=/d"}, "/d", true},
		{"home", []string{"HOME=/h"}, "/h/.local/share", true},
		{"relative data home falls back to home", []string{"HOME=/h", "XDG_DATA_HOME=d"}, "/h/.local/share", true},
		{"neither", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, ok := PathsFor(tt.environ)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if !ok {
				return
			}
			want := Paths{
				Entry: tt.dir + "/applications/" + AppID + ".desktop",
				Icon:  tt.dir + "/icons/hicolor/256x256/apps/" + AppID + ".png",
			}
			if p != want {
				t.Errorf("PathsFor = %+v, want %+v", p, want)
			}
		})
	}
}

func TestInstall(t *testing.T) {
	const exe = "/opt/screeps/go-screeps"
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		// before prepares the files Install finds.
		before func(t *testing.T, p Paths)
		// written is whether Install is to write the desktop file.
		written bool
	}{
		{"missing", func(*testing.T, Paths) {}, true},
		{"other executable", func(t *testing.T, p Paths) {
			if err := Install(p, "/elsewhere/go-screeps"); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"current", func(t *testing.T, p Paths) {
			if err := Install(p, exe); err != nil {
				t.Fatal(err)
			}
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			p := Paths{Entry: filepath.Join(dir, "applications", AppID+".desktop"), Icon: filepath.Join(dir, "icons", AppID+".png")}
			tt.before(t, p)
			for _, f := range []string{p.Entry, p.Icon} {
				if err := os.Chtimes(f, old, old); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			if err := Install(p, exe); err != nil {
				t.Fatal(err)
			}
			checkInstalled(t, p, exe, old, tt.written, tt.name == "missing")
		})
	}
}

// checkInstalled checks the desktop file and icon Install left at p, and that it rewrote the
// desktop file only when written and the icon only when iconNew, judged by the mtime old.
func checkInstalled(t *testing.T, p Paths, exe string, old time.Time, written, iconNew bool) {
	t.Helper()
	got, err := os.ReadFile(p.Entry)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := Entry(exe, p.Icon)
	if string(got) != want {
		t.Errorf("desktop file:\n%s\nwant:\n%s", got, want)
	}
	for _, line := range []string{"Icon=" + p.Icon, "StartupWMClass=" + AppID, `Exec="` + exe + `"`} {
		if !strings.Contains(string(got), line+"\n") {
			t.Errorf("desktop file has no line %q", line)
		}
	}
	icon, err := os.ReadFile(p.Icon)
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(icon)); err != nil || img.Bounds().Dx() != iconSize {
		t.Errorf("icon file is not a %dpx PNG: %v", iconSize, err)
	}
	for _, f := range []string{p.Entry, p.Icon} {
		st, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		if rewritten := !st.ModTime().Equal(old); f == p.Entry && rewritten != written {
			t.Errorf("desktop file rewritten = %v, want %v", rewritten, written)
		} else if f == p.Icon && !iconNew && rewritten {
			t.Error("an unchanged icon was written again")
		}
	}
}

func TestIcon_TransparentCornersOpaqueCentre(t *testing.T) {
	for _, size := range IconSizes {
		img := Icon(size)
		if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
			t.Fatalf("Icon(%d) is %v", size, b)
		}
		if a := img.NRGBAAt(0, 0).A; a != 0 {
			t.Errorf("Icon(%d) corner alpha = %d, want 0", size, a)
		}
		if a := img.NRGBAAt(size/2, size/2).A; a != 255 {
			t.Errorf("Icon(%d) centre alpha = %d, want 255", size, a)
		}
	}
}

func TestIcon_DrawsTheCube(t *testing.T) {
	img := Icon(256)
	// Above the centre is the top face, below-left the left face, below-right the right face.
	for _, c := range []struct {
		x, y int
		want string
	}{{128, 80, "top"}, {90, 170, "left"}, {166, 170, "right"}, {128, 20, "tile"}} {
		got := img.NRGBAAt(c.x, c.y)
		want := map[string]color.NRGBA{"top": top, "left": left, "right": right, "tile": tile}[c.want]
		if got != want {
			t.Errorf("(%d, %d) = %v, want the %s colour %v", c.x, c.y, got, c.want, want)
		}
	}
}
