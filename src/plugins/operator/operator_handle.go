package operator

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/render"
	"arknights_bot/utils/search"
	"log"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
)

// OperatorHandle 干员查询
func OperatorHandle(c *tgbotapi.Context) error {
	name := c.Message.CommandArguments()
	if name == "" {
		return notice.ChooseInline(c, "请选择要查询的干员", "选择干员", "干员-")
	}
	op := search.GetOperatorByName(name)
	if op.Name == "" {
		messagecleaner.AddDelQueue(c.ChatID(), c.Message.MessageID, config.MsgDelDelay)
		return notice.Brief(c, "查无此人，请输入正确的干员名称。")
	}
	name = op.Name

	stop := c.UploadingPhoto()
	defer stop()
	wiki := tgbotapi.NewKeyboard().Row(tgbotapi.URLBtn("查看详情", viper.GetString("api.wiki")+name))

	// 发过的卡片直接用 file_id 再发一次。
	// 缓存键带版本号：卡片样式调整后需要重新出图，改这里即可让旧缓存失效
	key := "operator:v2:" + name
	if fileId := cache.RedisGet(key); fileId != "" {
		_, err := c.ReplyPhoto(tgbotapi.FileID(fileId), tgbotapi.WithKeyboard(wiki))
		return err
	}

	operator := ParseOperator(name)
	pic, err := render.Image("Operator.tmpl", operator, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成干员图片失败:", err)
		return notice.Tip(c, "图片生成失败，请稍后重试。")
	}
	msg, err := c.ReplyPhoto(tgbotapi.FileBytes{Bytes: pic}, tgbotapi.WithKeyboard(wiki))
	if err != nil {
		return err
	}
	// wiki 抓取失败时卡片内容不全，不缓存，下次查询重新生成
	if operator.ProfessionBranch.Name != "" {
		cache.RedisSet(key, msg.Photo[0].FileID, 0)
	}
	return nil
}
