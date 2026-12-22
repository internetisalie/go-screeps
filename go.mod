module go-screeps

go 1.27.5

require (
	github.com/bankai-tensei/gowaku v0.3.0
	github.com/gorilla/websocket v1.5.3
	github.com/internetisalie/golua v0.5.0-internetisalie.5
	golang.org/x/image v0.47.0
)

require (
	github.com/arnodel/strftime v0.1.6 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/godbus/dbus/v5 v5.2.4 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

// The fork keeps gowaku's module path, which gowaku-webview and loom-desktop share.
replace github.com/bankai-tensei/gowaku => github.com/internetisalie/gowaku v0.3.0-internetisalie.6
