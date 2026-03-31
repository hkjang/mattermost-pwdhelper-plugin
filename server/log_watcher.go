package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/pkg/errors"
)

const (
	logWatcherPollInterval = 2 * time.Second
	reservationTTL         = 10 * time.Minute
	sentHistoryTTL         = 7 * 24 * time.Hour
)

type authFailureLogEntry struct {
	Msg      string `json:"msg"`
	Username string `json:"username"`
}

func (p *Plugin) restartLogWatcher(cfg *configuration) {
	p.stopLogWatcher()

	if missingFields := cfg.missingRequiredFields(); len(missingFields) > 0 {
		p.API.LogWarn(
			"Password helper log watcher is disabled until the required settings are configured",
			"missing_fields",
			strings.Join(missingFields, ", "),
		)
		return
	}

	p.logWatcherLock.Lock()
	defer p.logWatcherLock.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	p.logWatcherCancel = cancel
	p.logWatcherWG.Add(1)

	go func() {
		defer p.logWatcherWG.Done()
		p.runLogWatcher(ctx, cfg.Clone())
	}()
}

func (p *Plugin) stopLogWatcher() {
	p.logWatcherLock.Lock()
	cancel := p.logWatcherCancel
	p.logWatcherCancel = nil
	p.logWatcherLock.Unlock()

	if cancel != nil {
		cancel()
	}

	p.logWatcherWG.Wait()
}

func (p *Plugin) runLogWatcher(ctx context.Context, cfg *configuration) {
	p.API.LogInfo(
		"Starting password helper log watcher",
		"log_file_path",
		cfg.LogFilePath,
		"match_message_substring",
		cfg.MatchMessageSubstring,
	)

	ticker := time.NewTicker(logWatcherPollInterval)
	defer ticker.Stop()

	var (
		offset       int64
		initialized  bool
		pendingLine  string
		lastErrorKey string
	)

	for {
		select {
		case <-ctx.Done():
			p.API.LogInfo("Stopping password helper log watcher", "log_file_path", cfg.LogFilePath)
			return
		default:
		}

		err := p.pollLogFile(cfg, &offset, &initialized, &pendingLine)
		if err != nil {
			errorKey := err.Error()
			if errorKey != lastErrorKey {
				p.API.LogWarn("Failed to poll password helper log file", "log_file_path", cfg.LogFilePath, "error", err.Error())
				lastErrorKey = errorKey
			}
		} else {
			lastErrorKey = ""
		}

		select {
		case <-ctx.Done():
			p.API.LogInfo("Stopping password helper log watcher", "log_file_path", cfg.LogFilePath)
			return
		case <-ticker.C:
		}
	}
}

func (p *Plugin) pollLogFile(cfg *configuration, offset *int64, initialized *bool, pendingLine *string) error {
	info, err := os.Stat(cfg.LogFilePath)
	if err != nil {
		return errors.Wrap(err, "failed to stat log file")
	}

	if !*initialized {
		*offset = info.Size()
		*initialized = true
		return nil
	}

	if info.Size() < *offset {
		p.API.LogInfo("Detected log rotation or truncation; rewinding watcher", "log_file_path", cfg.LogFilePath)
		*offset = 0
		*pendingLine = ""
	}

	file, err := os.Open(cfg.LogFilePath) //nolint:gosec
	if err != nil {
		return errors.Wrap(err, "failed to open log file")
	}
	defer func() { _ = file.Close() }()

	if _, err = file.Seek(*offset, io.SeekStart); err != nil {
		return errors.Wrap(err, "failed to seek log file")
	}

	chunk, err := io.ReadAll(file)
	if err != nil {
		return errors.Wrap(err, "failed to read appended log data")
	}
	if len(chunk) == 0 {
		return nil
	}

	*offset += int64(len(chunk))
	*pendingLine += string(chunk)

	lines := strings.Split(*pendingLine, "\n")
	*pendingLine = lines[len(lines)-1]

	for _, rawLine := range lines[:len(lines)-1] {
		if err := p.processLogLine(cfg, rawLine); err != nil {
			p.API.LogError("Failed to process password helper log entry", "error", err.Error())
		}
	}

	return nil
}

func (p *Plugin) processLogLine(cfg *configuration, rawLine string) error {
	line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
	if line == "" {
		return nil
	}

	if !strings.Contains(strings.ToLower(line), strings.ToLower(cfg.MatchMessageSubstring)) {
		return nil
	}

	// Save to recent logs buffer to be visible in the admin settings!
	p.addRecentLog(time.Now().Format("2006-01-02 15:04:05") + " | " + line)

	// Extract JSON part by finding the first '{'
	jsonPart := line
	if idx := strings.Index(line, "{"); idx != -1 {
		jsonPart = line[idx:]
	}

	var entry authFailureLogEntry
	if err := json.Unmarshal([]byte(jsonPart), &entry); err != nil {
		p.API.LogDebug("Matched log line is not valid JSON; skipping email", "error", err.Error(), "jsonPart", jsonPart)
		return nil
	}

	username := strings.TrimSpace(entry.Username)
	if username == "" {
		p.API.LogWarn("Matched authentication failure log entry without a username field")
		return nil
	}

	return p.sendGuideMailIfNeeded(cfg, username)
}

func (p *Plugin) sendGuideMailIfNeeded(cfg *configuration, username string) error {
	dedupeKey := fmt.Sprintf("guide-mail:%s:%s", username, time.Now().In(time.Local).Format("2006-01-02"))
	reservationValue := []byte("reserved:" + time.Now().UTC().Format(time.RFC3339Nano))

	stored, appErr := p.API.KVSetWithOptions(dedupeKey, reservationValue, model.PluginKVSetOptions{
		Atomic:          true,
		OldValue:        nil,
		ExpireInSeconds: int64(reservationTTL / time.Second),
	})
	if appErr != nil {
		return errors.Wrap(appErr, "failed to reserve daily guide mail slot")
	}
	if !stored {
		return nil
	}

	releaseReservation := func(err error) error {
		released, appErr := p.API.KVCompareAndDelete(dedupeKey, reservationValue)
		if appErr != nil {
			p.API.LogError("Failed to release guide mail reservation", "key", dedupeKey, "error", appErr.Error())
			return err
		}
		if !released {
			p.API.LogWarn("Guide mail reservation was already changed before release", "key", dedupeKey)
		}
		return err
	}

	user, appErr := p.API.GetUserByUsername(username)
	if appErr != nil {
		return releaseReservation(errors.Wrap(appErr, "failed to look up user by username"))
	}
	if user == nil {
		return releaseReservation(errors.Errorf("user lookup returned nil for %s", username))
	}

	email := strings.TrimSpace(user.Email)
	if email == "" {
		return releaseReservation(errors.Errorf("user %s does not have an email address", username))
	}

	if appErr = p.API.SendMail(email, loginGuideEmailSubject, buildGuideEmailBody(cfg)); appErr != nil {
		return releaseReservation(errors.Wrap(appErr, "failed to send login guide email"))
	}

	updated, appErr := p.API.KVSetWithOptions(dedupeKey, []byte("sent:"+time.Now().UTC().Format(time.RFC3339Nano)), model.PluginKVSetOptions{
		Atomic:          true,
		OldValue:        reservationValue,
		ExpireInSeconds: int64(sentHistoryTTL / time.Second),
	})
	if appErr != nil {
		return errors.Wrap(appErr, "failed to persist guide mail history")
	}
	if !updated {
		p.API.LogWarn("Guide mail history reservation changed before sent marker was written", "key", dedupeKey)
	}

	p.API.LogInfo("Sent login guide email", "username", username, "email", email, "key", dedupeKey)
	return nil
}

func buildGuideEmailBody(cfg *configuration) string {
	message := strings.ReplaceAll(html.EscapeString(cfg.GuideMessage), "\n", "<br>")
	guideURL := html.EscapeString(cfg.GuideURL)

	return fmt.Sprintf(
		"<p>%s</p><p><a href=\"%s\">%s</a></p>",
		message,
		guideURL,
		guideURL,
	)
}
