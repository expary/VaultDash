package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBotHealth(t *testing.T) {
	ctx, s := t.Context(), testStore(t)
	require.NoError(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{SealedToken: seal(t, s, mockToken)}))
	var entry model.TgBot
	require.NoError(t, s.db.First(&entry).Error)
	require.Equal(t, "unchecked", entry.Status)
	require.Nil(t, entry.CheckedAt)
	for _, tc := range []struct {
		name       string
		code       int
		body, want string
	}{
		{"available", 200, `{"ok":true,"result":{"id":123456789,"is_bot":true}}`, "available"},
		{"unauthorized", 401, `{"ok":false,"error_code":401}`, "invalid"},
		{"not found", 404, `{"ok":false,"error_code":404}`, "invalid"},
		{"wrong identity", 200, `{"ok":true,"result":{"id":777,"is_bot":true}}`, "unknown"},
		{"not a bot", 200, `{"ok":true,"result":{"id":123456789,"is_bot":false}}`, "unknown"},
		{"rate limited", 429, `{"ok":false,"error_code":429}`, "unknown"},
		{"gateway failure", 502, `bad gateway`, "unknown"},
		{"invalid JSON", 200, `{}`, "unknown"},
		{"redirect", 302, ``, "unknown"},
		{"timeout", 0, ``, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, "api.telegram.org", r.URL.Host)
				require.Equal(t, "https", r.URL.Scheme)
				require.Equal(t, http.MethodPost, r.Method)
				require.Equal(t, "/bot"+mockToken+"/getMe", r.URL.Path)
				if tc.code == 0 {
					return nil, context.DeadlineExceeded
				}
				return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			_, err := s.CheckTgBot(ctx, 2, entry.ID)
			require.ErrorIs(t, err, errMissing)
			require.Zero(t, calls)
			result, err := s.CheckTgBot(ctx, 1, entry.ID)
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			require.Equal(t, tc.want, result.Status)
			require.NotNil(t, result.CheckedAt)
			data, err := json.Marshal(result)
			require.NoError(t, err)
			require.NotContains(t, string(data), "TEST_ONLY")
			var row model.TgBot
			require.NoError(t, s.db.First(&row, entry.ID).Error)
			require.Equal(t, tc.want, row.Status)
			require.True(t, result.CheckedAt.Equal(*row.CheckedAt))
			require.True(t, entry.UpdatedAt.Equal(row.UpdatedAt))
		})
	}
}

func TestReplacementIgnoresOldCheck(t *testing.T) {
	ctx, s := t.Context(), testStore(t)
	require.NoError(t, s.CreateTgBot(ctx, 1, request.TgBotInfo{SealedToken: seal(t, s, mockToken)}))
	var entry model.TgBot
	require.NoError(t, s.db.First(&entry).Error)
	rotate := false
	s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if rotate {
			require.NoError(t, s.UpdateTgBot(ctx, 1, entry.ID, request.TgBotInfo{SealedToken: seal(t, s, mockToken+"_rotated")}))
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"id":123456789,"is_bot":true}}`))}, nil
	})
	_, err := s.CheckTgBot(ctx, 1, entry.ID)
	require.NoError(t, err)
	require.NoError(t, s.UpdateTgBot(ctx, 1, entry.ID, request.TgBotInfo{Name: "renamed"}))
	require.NoError(t, s.db.First(&entry).Error)
	require.Equal(t, "available", entry.Status)
	require.NotNil(t, entry.CheckedAt)
	rotate = true
	_, err = s.CheckTgBot(ctx, 1, entry.ID)
	require.ErrorIs(t, err, errMissing)
	var updated model.TgBot
	require.NoError(t, s.db.First(&updated, entry.ID).Error)
	require.Equal(t, "unchecked", updated.Status)
	require.Nil(t, updated.CheckedAt)
}
