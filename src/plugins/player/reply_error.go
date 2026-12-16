package player

import (
	"arknights_bot/plugins/notice"
	"errors"
	"log"
	"net/url"

	"gorm.io/gorm"
)

// replyLoadError 提示获取数据失败的原因。
// 用纯文本发送：错误信息里常有 [ ] . 等字符，按 Markdown 发送会被 Telegram 拒收。
func (q *query) replyLoadError(err error) error {
	log.Println("获取玩家数据失败:", err)
	return notice.Tip(q.Context, loadErrorText(err))
}

// replyRenderError 提示出图失败，具体原因只写日志
func (q *query) replyRenderError(err error) error {
	log.Println("生成图片失败:", err)
	return notice.Tip(q.Context, "图片生成失败，请稍后重试。")
}

// loadErrorText 网络错误的原文带有完整请求地址（含 uid 等参数），不能发到群里
func loadErrorText(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return "网络请求失败，请稍后重试。"
	}
	return err.Error()
}

// checkDB 把数据库错误转成可以展示给用户的提示，原始错误只写日志
func checkDB(res *gorm.DB) error {
	if res.Error == nil {
		return nil
	}
	log.Println("数据库操作失败:", res.Error)
	return errors.New("数据库操作失败，请稍后重试。")
}
