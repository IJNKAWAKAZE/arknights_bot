package system

import (
	"arknights_bot/utils/render"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"time"
)

// CalendarHandle 活动日历
func CalendarHandle(c *tgbotapi.Context) error {
	stop := c.UploadingPhoto()
	defer stop()

	calendar, err := loadCalendar()
	if err != nil {
		log.Println("获取活动日历失败:", err)
		_, err := c.Reply("活动日历获取失败，请稍后重试。", tgbotapi.DeleteAfter(5*time.Second))
		return err
	}
	pic, err := render.Image("Calendar.tmpl", calendar, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成活动日历图片失败:", err)
		_, err := c.Reply(renderFailed, tgbotapi.DeleteAfter(5*time.Second))
		return err
	}
	_, err = c.ReplyDocument(tgbotapi.FileBytes{Bytes: pic, Name: "calendar.jpg"})
	return err
}
