package skin

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/media"
	"arknights_bot/utils/search"
	"fmt"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/tidwall/sjson"
)

// SkinHandle 干员皮肤查询：把皮肤图做成一个 Telegraph 页面，回复页面链接
func SkinHandle(c *tgbotapi.Context) error {
	name := c.Message.CommandArguments()
	if name == "" {
		return notice.ChooseInline(c, "请选择要查询的干员", "选择干员", "皮肤-")
	}
	operator := search.GetOperatorByName(name)
	if operator.Name == "" {
		messagecleaner.AddDelQueue(c.ChatID(), c.Message.MessageID, config.MsgDelDelay)
		return notice.Brief(c, "查无此人，请输入正确的干员名称。")
	}

	stop := c.Typing()
	defer stop()

	// Telegraph 页面内容：每个皮肤一个标题加一张图
	content := "[]"
	for _, skin := range operator.Skins {
		if skin.Name != "" {
			title, _ := sjson.Set("{}", "tag", "h4")
			title, _ = sjson.Set(title, "children", []string{skin.Name})
			content, _ = sjson.SetRaw(content, "-1", title)
		}
		img, _ := sjson.Set("", "attrs.src", skin.Url)
		img, _ = sjson.Set(img, "tag", "img")
		content, _ = sjson.SetRaw(content, "-1", img)
	}
	skinUrl, err := media.CreateTelegraphPage(content, name+"的皮肤")
	if err != nil {
		_ = notice.Tip(c, "生成皮肤页面失败，请稍后重试。")
		return err
	}
	_, err = c.Reply(fmt.Sprintf("[%s的皮肤](%s)", name, skinUrl), tgbotapi.WithMarkdownV2())
	return err
}
