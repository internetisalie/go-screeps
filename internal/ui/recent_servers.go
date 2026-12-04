package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// recentServersKept is how many servers the Remote Server dialog offers.
const recentServersKept = 5

// recentServer is a server connected to before, with the email used. Passwords are not kept.
type recentServer struct {
	URL   string `json:"url"`
	Email string `json:"email"`
}

// recentServers keeps the servers connected to last in a file, newest first. With path empty it
// keeps nothing.
type recentServers struct{ path string }

func defaultRecentServers() recentServers {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return recentServers{filepath.Join(dir, "go-screeps", "recent_servers.json")}
	}
	return recentServers{}
}

// list is the servers, newest first; an unreadable file is an empty list.
func (r recentServers) list() []recentServer {
	if r.path == "" {
		return nil
	}
	data, err := os.ReadFile(r.path)
	if err != nil {
		return nil
	}
	var servers []recentServer
	if json.Unmarshal(data, &servers) != nil {
		return nil
	}
	return servers
}

// use puts server first, keeping recentServersKept.
func (r recentServers) use(server recentServer) {
	if r.path == "" || server.URL == "" {
		return
	}
	servers := slices.DeleteFunc(r.list(), func(s recentServer) bool { return s.URL == server.URL })
	servers = append([]recentServer{server}, servers...)
	servers = servers[:min(len(servers), recentServersKept)]
	data, err := json.MarshalIndent(servers, "", "  ")
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(r.path), 0o755) == nil {
		_ = os.WriteFile(r.path, data, 0o600)
	}
}
