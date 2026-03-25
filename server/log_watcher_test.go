package main

import (
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestProcessLogLineSendsGuideMail(t *testing.T) {
	t.Helper()

	api := &plugintest.API{}
	defer api.AssertExpectations(t)

	plugin := &Plugin{}
	plugin.SetAPI(api)

	cfg := &configuration{
		LogFilePath:           defaultLogFilePath,
		GuideURL:              "https://docs.example.com/mattermost-login",
		GuideMessage:          "로그인 실패가 감지되어 안내 문서를 전달드립니다.",
		MatchMessageSubstring: defaultMatchMessageSubstring,
	}

	key := "guide-mail:alice:" + time.Now().In(time.Local).Format("2006-01-02")

	api.On(
		"KVSetWithOptions",
		key,
		mock.MatchedBy(func(value []byte) bool {
			return strings.HasPrefix(string(value), "reserved:")
		}),
		mock.MatchedBy(func(options model.PluginKVSetOptions) bool {
			return options.Atomic && options.OldValue == nil && options.ExpireInSeconds == int64(reservationTTL/time.Second)
		}),
	).Return(true, (*model.AppError)(nil)).Once()

	api.On("GetUserByUsername", "alice").Return(&model.User{
		Username: "alice",
		Email:    "alice@example.com",
	}, (*model.AppError)(nil)).Once()

	api.On(
		"SendMail",
		"alice@example.com",
		loginGuideEmailSubject,
		mock.MatchedBy(func(body string) bool {
			return strings.Contains(body, cfg.GuideMessage) && strings.Contains(body, cfg.GuideURL)
		}),
	).Return((*model.AppError)(nil)).Once()

	api.On(
		"KVSetWithOptions",
		key,
		mock.MatchedBy(func(value []byte) bool {
			return strings.HasPrefix(string(value), "sent:")
		}),
		mock.MatchedBy(func(options model.PluginKVSetOptions) bool {
			return options.Atomic && len(options.OldValue) > 0 && options.ExpireInSeconds == int64(sentHistoryTTL/time.Second)
		}),
	).Return(true, (*model.AppError)(nil)).Once()

	api.On(
		"LogInfo",
		"Sent login guide email",
		"username",
		"alice",
		"email",
		"alice@example.com",
		"key",
		key,
	).Return().Once()

	err := plugin.processLogLine(cfg, `{"msg":"password was incorrect for this login attempt","username":"alice"}`)
	require.NoError(t, err)
}

func TestProcessLogLineSkipsWhenDailyMailAlreadyReserved(t *testing.T) {
	t.Helper()

	api := &plugintest.API{}
	defer api.AssertExpectations(t)

	plugin := &Plugin{}
	plugin.SetAPI(api)

	cfg := &configuration{
		LogFilePath:           defaultLogFilePath,
		GuideURL:              "https://docs.example.com/mattermost-login",
		GuideMessage:          defaultGuideMessage,
		MatchMessageSubstring: defaultMatchMessageSubstring,
	}

	key := "guide-mail:bob:" + time.Now().In(time.Local).Format("2006-01-02")

	api.On(
		"KVSetWithOptions",
		key,
		mock.MatchedBy(func(value []byte) bool {
			return strings.HasPrefix(string(value), "reserved:")
		}),
		mock.MatchedBy(func(options model.PluginKVSetOptions) bool {
			return options.Atomic && options.OldValue == nil && options.ExpireInSeconds == int64(reservationTTL/time.Second)
		}),
	).Return(false, (*model.AppError)(nil)).Once()

	err := plugin.processLogLine(cfg, `{"msg":"password was incorrect","username":"bob"}`)
	require.NoError(t, err)
}

func TestProcessLogLineReleasesReservationWhenLookupFails(t *testing.T) {
	t.Helper()

	api := &plugintest.API{}
	defer api.AssertExpectations(t)

	plugin := &Plugin{}
	plugin.SetAPI(api)

	cfg := &configuration{
		LogFilePath:           defaultLogFilePath,
		GuideURL:              "https://docs.example.com/mattermost-login",
		GuideMessage:          defaultGuideMessage,
		MatchMessageSubstring: defaultMatchMessageSubstring,
	}

	key := "guide-mail:charlie:" + time.Now().In(time.Local).Format("2006-01-02")

	api.On(
		"KVSetWithOptions",
		key,
		mock.MatchedBy(func(value []byte) bool {
			return strings.HasPrefix(string(value), "reserved:")
		}),
		mock.MatchedBy(func(options model.PluginKVSetOptions) bool {
			return options.Atomic && options.OldValue == nil && options.ExpireInSeconds == int64(reservationTTL/time.Second)
		}),
	).Return(true, (*model.AppError)(nil)).Once()

	api.On("GetUserByUsername", "charlie").Return((*model.User)(nil), model.NewAppError("GetUserByUsername", "", nil, "lookup failed", 500)).Once()

	api.On(
		"KVCompareAndDelete",
		key,
		mock.MatchedBy(func(value []byte) bool {
			return strings.HasPrefix(string(value), "reserved:")
		}),
	).Return(true, (*model.AppError)(nil)).Once()

	err := plugin.processLogLine(cfg, `{"msg":"password was incorrect","username":"charlie"}`)
	require.Error(t, err)
}
