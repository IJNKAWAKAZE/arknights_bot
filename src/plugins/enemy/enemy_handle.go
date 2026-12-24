package enemy

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/render"
	"log"
	"net/url"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
)

// EnemyHandle 敌人查询
func EnemyHandle(c *tgbotapi.Context) error {
	name := c.Message.CommandArguments()
	if name == "" {
		return notice.ChooseInline(c, "请选择要查询的敌人", "选择敌人", "敌人-")
	}
	// 别名换成正式名称
	config.DataMu.RLock()
	if enemyName, has := config.EnemyName[name]; has {
		name = enemyName
	}
	config.DataMu.RUnlock()

	stop := c.UploadingPhoto()
	defer stop()
	wiki := tgbotapi.NewKeyboard().Row(tgbotapi.URLBtn("查看详情", viper.GetString("api.wiki")+url.PathEscape(name)))

	// 发过的卡片直接用 file_id 再发一次
	key := "enemy:" + name
	if fileId := cache.RedisGet(key); fileId != "" {
		_, err := c.ReplyDocument(tgbotapi.FileID(fileId), tgbotapi.WithKeyboard(wiki))
		return err
	}

	enemy := ParseEnemy(name)
	if enemy.Name == "" {
		messagecleaner.AddDelQueue(c.ChatID(), c.Message.MessageID, config.MsgDelDelay)
		return notice.Brief(c, "未查询到此敌人，请输入正确的敌人名称。")
	}
	pic, err := render.Image("Enemy.tmpl", enemy, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成敌人图片失败:", err)
		return notice.Tip(c, "图片生成失败，请稍后重试。")
	}
	msg, err := c.ReplyDocument(tgbotapi.FileBytes{Bytes: pic, Name: "enemy.jpg"}, tgbotapi.WithKeyboard(wiki))
	if err != nil {
		return err
	}
	cache.RedisSet(key, msg.Document.FileID, 0)
	return nil
}
