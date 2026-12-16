package player

import (
	"arknights_bot/utils/render"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// page 描述一张查询图片：用哪个模板、多大、怎么发送
type page struct {
	template string
	scale    float64
	waitMs   float64 // 截图前额外等待的时间，用于图表动画
	document string  // 以文件形式发送时的文件名，为空则作为图片发送
}

// show 返回命令的执行函数：取数据 → 渲染 → 发送
func (p page) show(load func(q *query) (any, error)) func(q *query) error {
	return func(q *query) error {
		action := "upload_photo"
		if p.document != "" {
			action = "upload_document"
		}
		_, _ = q.API().SendChatAction(q.ChatID(), action)

		data, err := load(q)
		if err != nil {
			return q.replyLoadError(err)
		}
		pic, err := render.Image(p.template, data, render.Options{Scale: p.scale, WaitMs: p.waitMs})
		if err != nil {
			return q.replyRenderError(err)
		}
		if p.document != "" {
			_, err = q.ReplyDocument(tgbotapi.FileBytes{Bytes: pic, Name: p.document})
		} else {
			_, err = q.ReplyPhoto(tgbotapi.FileBytes{Bytes: pic, Name: "image.jpg"})
		}
		return err
	}
}
