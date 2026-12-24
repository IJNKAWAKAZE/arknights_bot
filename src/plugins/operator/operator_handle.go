package operator

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/render"
	"arknights_bot/utils/search"
	"log"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
)

// OperatorHandle 干员查询
func OperatorHandle(c *tgbotapi.Context) error {
	update := c.Update
	text := "干员-"
	chatId := update.Message.Chat.ID
	messageId := update.Message.MessageID
	name := update.Message.CommandArguments()
	if name == "" {
		c.Delete()
		inlineKeyboardMarkup := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.InlineKeyboardButton{
					Text:                         "选择干员",
					SwitchInlineQueryCurrentChat: &text,
				},
			),
		)
		sendMessage := tgbotapi.NewMessage(chatId, "请选择要查询的干员")
		sendMessage.ReplyMarkup = inlineKeyboardMarkup
		msg, err := config.Arknights.Send(sendMessage)
		if err != nil {
			return err
		}
		messagecleaner.AddDelQueue(msg.Chat.ID, msg.MessageID, config.MsgDelDelay)
		return nil
	}
	op := search.GetOperatorByName(name)
	if op.Name == "" {
		msg, err := config.Arknights.ReplyText(update.Message.Chat.ID, messageId, "查无此人，请输入正确的干员名称。")
		messagecleaner.AddDelQueue(chatId, messageId, config.MsgDelDelay)
		if err != nil {
			return err
		}
		messagecleaner.AddDelQueue(msg.Chat.ID, msg.MessageID, config.MsgDelDelay)
		return nil
	}
	name = op.Name
	_, _ = config.Arknights.SendChatAction(chatId, "upload_photo")

	wikiURL := viper.GetString("api.wiki") + name
	inlineKeyboardMarkup := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.InlineKeyboardButton{
				Text: "查看详情",
				URL:  &wikiURL,
			},
		),
	)

	fileId := ""
	// 缓存键带版本号：卡片样式调整后需要重新出图，改这里即可让旧缓存失效
	key := "operator:v2:" + name
	if cache.RedisIsExists(key) {
		fileId = cache.RedisGet(key)
	}

	if fileId != "" {
		sendPhoto := tgbotapi.NewPhoto(chatId, tgbotapi.FileID(fileId))
		sendPhoto.ReplyToMessageID = messageId
		sendPhoto.ReplyMarkup = inlineKeyboardMarkup
		config.Arknights.Send(sendPhoto)
		return nil
	}

	operator := ParseOperator(name)
	pic, err := render.Image("Operator.tmpl", operator, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成干员图片失败:", err)
		config.Arknights.ReplyText(chatId, messageId, "图片生成失败，请稍后重试。")
		return nil
	}
	sendPhoto := tgbotapi.NewPhoto(chatId, tgbotapi.FileBytes{Bytes: pic})
	sendPhoto.ReplyMarkup = inlineKeyboardMarkup
	sendPhoto.ReplyToMessageID = messageId
	msg, err := config.Arknights.Send(sendPhoto)
	if err != nil {
		log.Println(err)
		return err
	}
	// wiki 抓取失败时卡片内容不全，不缓存，下次查询重新生成
	if operator.ProfessionBranch.Name != "" {
		cache.RedisSet(key, msg.Photo[0].FileID, 0)
	}
	return nil
}
