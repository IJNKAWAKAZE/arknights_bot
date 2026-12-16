package system

import (
	"arknights_bot/plugins/datasource"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/localassets"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// UpdateHandle 更新数据源，仅拥有者可用
func UpdateHandle(c *tgbotapi.Context) error {
	notice.CleanCommand(c)
	if err := notice.Brief(c, "开始更新数据源"); err != nil {
		return err
	}
	// 更新需要一段时间，命令消息这时已经删除，所以不再引用它
	done := func(text string) error {
		return notice.Send(c, notice.Notice{Text: text, NoReply: true, AutoClean: true})
	}
	if err := datasource.UpdateDataSourceRunner(); err != nil {
		return done("数据源更新失败：" + err.Error() + "，详见日志")
	}
	text := "数据源更新结束"
	if localassets.Enabled() {
		text += "\n本地素材正在后台增量同步，首次全量下载较慢且会占用较多磁盘空间，完成情况见日志。"
	}
	return done(text)
}
