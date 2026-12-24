package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/utils/render"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
)

// CalendarHandle 活动日历
func CalendarHandle(c *tgbotapi.Context) error {
	chatId := c.ChatID()
	messageId := c.Message.MessageID
	stop := c.UploadingPhoto()
	defer stop()

	calendar, err := loadCalendar()
	if err != nil {
		log.Println("获取活动日历失败:", err)
		return replyTemporary(chatId, messageId, "活动日历获取失败，请稍后重试。")
	}
	pic, err := render.Image("Calendar.tmpl", calendar, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成活动日历图片失败:", err)
		return replyTemporary(chatId, messageId, renderFailed)
	}
	_, err = c.ReplyDocument(tgbotapi.FileBytes{Bytes: pic, Name: "calendar.jpg"})
	return err
}

// replyTemporary 回复一条 5 秒后自动删除的提示
func replyTemporary(chatId, messageId int64, text string) error {
	msg, err := config.Arknights.ReplyText(chatId, messageId, text)
	if err != nil {
		return err
	}
	messagecleaner.AddDelQueue(chatId, msg.MessageID, 5)
	return nil
}
