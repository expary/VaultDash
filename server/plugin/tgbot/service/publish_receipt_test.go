package service

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

// 两个页面同时打开待核对视频。另一个页面重发或确认后，旧页面的操作必须失效。
func TestPublishReceiptVersion(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	g := f.target("-203", false)
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(g.ID)))
	post := f.step(g.ID)
	require.NotZero(t, post.PostID)
	f.send = func(method string, _ map[string]any) (int, string) {
		require.Equal(t, "sendVideo", method)
		return 502, ""
	}
	first := f.step(g.ID)
	require.Equal(t, "uncertain", first.Status)
	require.Greater(t, first.Version, post.Version)
	update := func(action string, version uint) error {
		return f.s.UpdateTgPublishTask(ctx, 10, request.TgPublishAction{ID: first.ID, Version: version, Action: action})
	}
	require.ErrorIs(t, update("confirm", 0), errPublishState)
	require.NoError(t, update("resend", first.Version))
	repeated := f.step(g.ID)
	require.Equal(t, "uncertain", repeated.Status)
	require.Zero(t, repeated.SentVideos)
	require.Greater(t, repeated.Version, first.Version)
	for _, action := range []string{"confirm", "resend", "cancel"} {
		require.ErrorIs(t, update(action, first.Version), errPublishState)
	}
	require.Equal(t, repeated, f.task(g.ID))
	require.NoError(t, update("confirm", repeated.Version))
	second := f.step(g.ID)
	require.Equal(t, "uncertain", second.Status)
	require.Equal(t, 1, second.SentVideos)
	for _, action := range []string{"confirm", "resend", "cancel"} {
		require.ErrorIs(t, update(action, repeated.Version), errPublishState)
	}
	require.Equal(t, second, f.task(g.ID))
	require.NoError(t, update("confirm", second.Version))
	complete := f.task(g.ID)
	require.Equal(t, "success", complete.Status)
	require.Equal(t, 2, complete.SentVideos)
	require.Equal(t, post.PostID, complete.PostID)
}

func TestPublishPollingKeepsCancelVersion(t *testing.T) {
	f := newPublisher(t)
	ctx := t.Context()
	c := f.target("-201", false)
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(c.ID)))
	queued := f.task(c.ID)
	post := f.step(c.ID)
	require.Equal(t, "waiting", post.Status)
	require.Greater(t, post.Version, queued.Version)
	require.Equal(t, post.Version, f.step(c.ID).Version)
	cancel := request.TgPublishAction{ID: post.ID, Version: queued.Version, Action: "cancel"}
	require.ErrorIs(t, f.s.UpdateTgPublishTask(ctx, 10, cancel), errPublishState)
	cancel.Version = post.Version
	require.NoError(t, f.s.UpdateTgPublishTask(ctx, 10, cancel))
	require.Equal(t, "cancelled", f.task(c.ID).Status)
}
