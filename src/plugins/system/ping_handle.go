package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
)

// PingHandle 存活测试：回一个贴纸，命令和贴纸过一会儿都会删掉
func PingHandle(c *tgbotapi.Context) error {
	chatId := c.ChatID()
	sticker := tgbotapi.NewSticker(chatId, tgbotapi.FileID(viper.GetString("sticker.ping")))
	sticker.ReplyToMessageID = c.Message.MessageID
	msg, err := c.Bot.Send(sticker)
	messagecleaner.AddDelQueue(chatId, c.Message.MessageID, 5)
	if err != nil {
		return err
	}
	messagecleaner.AddDelQueue(chatId, msg.MessageID, config.MsgDelDelay)
	return nil
}
