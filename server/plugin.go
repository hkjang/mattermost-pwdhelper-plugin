package main

import (
	"context"
	"sync"

	"github.com/gorilla/mux"
	"github.com/mattermost/mattermost/server/public/plugin"
)

// Plugin implements the interface expected by the Mattermost server to communicate between the server and plugin processes.
type Plugin struct {
	plugin.MattermostPlugin

	// router is the HTTP router for handling API requests.
	router *mux.Router

	// configurationLock synchronizes access to the configuration.
	configurationLock sync.RWMutex

	// configuration is the active plugin configuration. Consult getConfiguration and
	// setConfiguration for usage.
	configuration *configuration

	logWatcherLock   sync.Mutex
	logWatcherCancel context.CancelFunc
	logWatcherWG     sync.WaitGroup

	recentLogsLock sync.RWMutex
	recentLogs     []string
}

// OnActivate is invoked when the plugin is activated. If an error is returned, the plugin will be deactivated.
func (p *Plugin) OnActivate() error {
	p.router = p.initRouter()
	return p.OnConfigurationChange()
}

// OnDeactivate is invoked when the plugin is deactivated.
func (p *Plugin) OnDeactivate() error {
	p.stopLogWatcher()
	return nil
}

// See https://developers.mattermost.com/extend/plugins/server/reference/

// addRecentLog stores the matched raw log line up to 20 recent entries.
func (p *Plugin) addRecentLog(line string) {
	p.recentLogsLock.Lock()
	defer p.recentLogsLock.Unlock()

	p.recentLogs = append(p.recentLogs, line)
	if len(p.recentLogs) > 20 {
		p.recentLogs = p.recentLogs[len(p.recentLogs)-20:]
	}
}

// getRecentLogs retrieves a copy of the recent logged lines.
func (p *Plugin) getRecentLogs() []string {
	p.recentLogsLock.RLock()
	defer p.recentLogsLock.RUnlock()

	copied := make([]string, len(p.recentLogs))
	copy(copied, p.recentLogs)
	return copied
}
