package initialize

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/router"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/clause"
)

func TestDeliveryQueueMigrationAndCommentOwner(t *testing.T) {
	db := installTestDB(t)
	require.NoError(t, db.Exec(`CREATE TABLE telegram_deliveries (
  id integer PRIMARY KEY AUTOINCREMENT, owner_id integer NOT NULL, bot_record_id integer NOT NULL,
  resource_id integer NOT NULL,share_id integer NOT NULL,user_id text NOT NULL,mode text NOT NULL,
  status text NOT NULL,link_code text NOT NULL,entry_code text,update_id integer NOT NULL,reserved numeric NOT NULL)`).Error)
	require.NoError(t, db.Exec(`CREATE UNIQUE INDEX idx_delivery_update ON telegram_deliveries(bot_record_id, update_id)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO telegram_deliveries (owner_id,bot_record_id,resource_id,share_id,user_id,mode,status,link_code,entry_code,update_id,reserved)
 VALUES (10,1,4,5,'900','page','partial','original','existing',101,1),
        (10,1,4,5,'901','page','partial','original','missing',102,1),
        (10,1,4,5,'901','page','partial','original','existing',103,1),
        (10,2,4,5,'900','page','partial','original','existing',104,1),
        (11,1,4,5,'900','page','partial','original','existing',105,1),
        (10,1,4,5,'900','page','success','original','existing',106,0)`).Error)
	require.NoError(t, db.AutoMigrate(&model.TgCommentLink{}))
	require.NoError(t, db.Create(&model.TgCommentLink{OwnerID: 10, BotRecordID: 1, TaskID: 6, PostID: 123, UserID: "900", Code: "existing", Status: "sent"}).Error)
	for range 2 {
		require.NoError(t, Gorm(db))
	}
	require.False(t, db.Migrator().HasIndex(&model.TgDelivery{}, "idx_delivery_update"))
	require.True(t, db.Migrator().HasIndex(&model.TgDelivery{}, "idx_delivery_queue_update"))
	var rows []model.TgDelivery
	require.NoError(t, db.Order("id").Find(&rows).Error)
	require.Len(t, rows, 6)
	require.EqualValues(t, 6, rows[0].CommentTaskID)
	for _, row := range rows {
		require.Zero(t, row.QueueEpoch)
		if row.UpdateID != 101 {
			require.Zero(t, row.CommentTaskID, "不能为缺失、归属不符或已结算的记录补齐帖子，更新号 %d", row.UpdateID)
		}
	}
	insert := func(epoch uint) int64 {
		job := rows[0]
		job.ID, job.QueueEpoch, job.UserID = 0, epoch, "902"
		q := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&job)
		require.NoError(t, q.Error)
		return q.RowsAffected
	}
	require.Zero(t, insert(0))
	require.EqualValues(t, 1, insert(1))
	require.Zero(t, insert(1))
}

func TestInternalUploadRoutes(t *testing.T) {
	engine := gin.New()
	router.RouterGroupApp.InitInternalUploads(engine.Group("/tgBot"))
	var routes []string
	for _, route := range engine.Routes() {
		routes = append(routes, route.Method+" "+route.Path)
	}
	require.ElementsMatch(t, []string{"POST /tgBot/createTgUploadTask", "POST /tgBot/importTgMessages", "POST /tgBot/uploadTgFileChunk", "POST /tgBot/completeTgUploadTask", "POST /tgBot/retryTgUploadTask", "POST /tgBot/cancelTgUploadTask", "GET /tgBot/getTgUploadTask"}, routes)
}
