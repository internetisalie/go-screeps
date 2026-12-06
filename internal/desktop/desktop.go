// Package desktop names the application to the Linux desktop: its app id, its icon, and the
// desktop file the desktop matches its windows with. GNOME on Wayland takes a window's icon from
// the desktop file named after the window's app id and from nothing else.
package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// AppID is the application's id on the desktop: the app_id of its Wayland windows, the class of
// their WM_CLASS on X11, and the name of its desktop file and icon.
const AppID = "net.internetisalie.GoScreeps"

// Name is the application's name in the desktop's launcher and window switcher.
const Name = "Go-Screeps"

// iconSize is the size of the icon file the desktop file names.
const iconSize = 256

// Paths are where Install writes the desktop file and its icon.
type Paths struct{ Entry, Icon string }

// PathsFor is where the desktop file and its icon go: under $XDG_DATA_HOME, or ~/.local/share.
// ok is false when neither variable is set.
func PathsFor(environ []string) (p Paths, ok bool) {
	dir := lookup(environ, "XDG_DATA_HOME")
	if !filepath.IsAbs(dir) {
		home := lookup(environ, "HOME")
		if home == "" {
			return Paths{}, false
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return Paths{
		Entry: filepath.Join(dir, "applications", AppID+".desktop"),
		Icon:  filepath.Join(dir, "icons", "hicolor", fmt.Sprintf("%dx%d", iconSize, iconSize), "apps", AppID+".png"),
	}, true
}

// Install writes the desktop file, which starts exe, and its icon, each only when it is missing
// or differs from what would be written, so a start with nothing changed writes nothing.
func Install(p Paths, exe string) error {
	entry, err := Entry(exe, p.Icon)
	if err != nil {
		return err
	}
	var icon bytes.Buffer
	if err := png.Encode(&icon, Icon(iconSize)); err != nil {
		return err
	}
	// The icon first: a desktop file naming an icon that is not there yet shows the default.
	for _, f := range []struct {
		path string
		data []byte
	}{{p.Icon, icon.Bytes()}, {p.Entry, []byte(entry)}} {
		if old, err := os.ReadFile(f.path); err == nil && bytes.Equal(old, f.data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return err
		}
		if err := writeFile(f.path, f.data); err != nil {
			return fmt.Errorf("write %s: %w", f.path, err)
		}
	}
	return nil
}

// Entry is the desktop file that starts exe and shows the icon file at icon. The icon is named by
// its path rather than by its name in the icon theme: an icon theme's cache that predates the file
// hides it from every lookup by name until the cache is rebuilt.
func Entry(exe, icon string) (string, error) {
	if strings.ContainsAny(exe+icon, "\x00\n\r") {
		return "", errors.New("the executable's or the icon's path cannot be written in a desktop file")
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + Name + "\n" +
		"Comment=Screeps simulator and bot workbench\n" +
		"Exec=" + execValue(exe) + "\n" +
		"Icon=" + strings.ReplaceAll(icon, `\`, `\\`) + "\n" +
		"StartupWMClass=" + AppID + "\n" +
		"Terminal=false\n" +
		"Categories=Game;Development;\n", nil
}

// execValue is path as the Exec key's value: quoted as the Desktop Entry Specification's Exec
// key quotes an argument, its percent signs doubled so none reads as a field code, and then its
// backslashes doubled, as the escaping of every string value requires.
func execValue(path string) string {
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(path)
	q = strings.ReplaceAll(`"`+q+`"`, `%`, `%%`)
	return strings.ReplaceAll(q, `\`, `\\`)
}

// writeFile replaces path with data in one step, through a file beside it, so the desktop never
// reads half a file.
func writeFile(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if err = f.Chmod(0o644); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func lookup(environ []string, key string) string {
	for i := len(environ) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(environ[i], "="); ok && k == key {
			return v
		}
	}
	return ""
}
