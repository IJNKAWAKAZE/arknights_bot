package player

import (
	"arknights_bot/config"
	"errors"
	"log"
	"net/url"
)

// replyLoadError 提示获取数据失败的原因。
// 用纯文本发送：错误信息里常有 [ ] . 等字符，按 Markdown 发送会被 Telegram 拒收。
func replyLoadError(chatId int64, messageId int64, err error) error {
	log.Println("获取玩家数据失败:", err)
	_, sendErr := config.Arknights.ReplyText(chatId, messageId, loadErrorText(err))
	return sendErr
}

// replyRenderError 提示出图失败，具体原因只写日志
func replyRenderError(chatId int64, messageId int64, err error) error {
	log.Println("生成图片失败:", err)
	_, sendErr := config.Arknights.ReplyText(chatId, messageId, "图片生成失败，请稍后重试。")
	return sendErr
}

// loadErrorText 网络错误的原文带有完整请求地址（含 uid 等参数），不能发到群里
func loadErrorText(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return "网络请求失败，请稍后重试。"
	}
	return err.Error()
}
