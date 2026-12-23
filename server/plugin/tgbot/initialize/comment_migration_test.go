package initialize

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/clause"
)

func TestCommentMessageMigration(t *testing.T) {
	db := installTestDB(t)
	require.NoError(t, db.Exec(`CREATE TABLE telegram_comment_links (
		id integer PRIMARY KEY AUTOINCREMENT, created_at datetime, owner_id integer NOT NULL,
		bot_record_id integer NOT NULL, task_id integer NOT NULL, post_id integer NOT NULL,
		user_id text NOT NULL, code text NOT NULL, status text, next_at datetime)`).Error)
	require.NoError(t, db.Exec(`CREATE UNIQUE INDEX idx_comment_recipient ON telegram_comment_links(task_id,post_id,user_id)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO telegram_comment_links (owner_id,bot_record_id,task_id,post_id,user_id,code,status)
		VALUES (10,1,5,201,'900','old1','sent'),(10,1,5,201,'901','old2','waiting')`).Error)
	for range 2 {
		require.NoError(t, Gorm(db))
	}
	require.False(t, db.Migrator().HasIndex(&model.TgCommentLink{}, "idx_comment_recipient"))
	require.True(t, db.Migrator().HasIndex(&model.TgCommentLink{}, "idx_comment_message"))
	var links []model.TgCommentLink
	require.NoError(t, db.Order("id").Find(&links).Error)
	require.Len(t, links, 2)
	require.Equal(t, "old1", links[0].Code)
	require.Equal(t, "old2", links[1].Code)
	require.Equal(t, "waiting", links[1].Status)
	require.Zero(t, links[1].CommentID)
	require.Empty(t, links[1].NoticeState)
	add := func(comment int64, code string) int64 {
		row := model.TgCommentLink{OwnerID: 10, BotRecordID: 1, TaskID: 5, PostID: 201, UserID: "900", DiscussionID: "-202", CommentID: comment, Code: code}
		tx := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		require.NoError(t, tx.Error)
		return tx.RowsAffected
	}
	require.EqualValues(t, 1, add(800, "new1"))
	require.EqualValues(t, 1, add(801, "new2"))
	require.Zero(t, add(801, "replay"))
}
