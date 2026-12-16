package system

import (
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/cache"
	"log"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// ClearHandle 按匹配规则清理缓存，仅拥有者可用
func ClearHandle(c *tgbotapi.Context) error {
	notice.CleanCommand(c)
	param := c.Message.CommandArguments()
	if param == "" {
		return notice.Brief(c, "参数不能为空")
	}
	res, ctx := cache.RedisScanKeys(param)
	for res.Next(ctx) {
		cache.RedisDel(res.Val())
	}
	if err := res.Err(); err != nil {
		log.Println("清理缓存失败:", err)
		return notice.Brief(c, "清理失败，详见日志")
	}
	return notice.Brief(c, "清理成功")
}
