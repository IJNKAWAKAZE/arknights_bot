package skin

import (
	"arknights_bot/config"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/media"
	"arknights_bot/utils/model"
	"arknights_bot/utils/search"
	"fmt"
	"log"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/tidwall/sjson"
)

// SkinHandle 干员皮肤查询：把全部立绘和皮肤放在一条富消息里，以幻灯片显示。
// Telegram 不接受富消息时，退回原来的做法：做成一个 Telegraph 页面，回复页面链接。
func SkinHandle(c *tgbotapi.Context) error {
	name := c.Message.CommandArguments()
	if name == "" {
		return notice.ChooseInline(c, "请选择要查询的干员", "选择干员", "皮肤-")
	}
	operator := search.GetOperatorByName(name)
	if operator.Name == "" {
		c.DeleteAfter(config.Get().MsgDelDelay)
		return notice.Brief(c, "查无此人，请输入正确的干员名称。")
	}

	stop := c.Typing()
	defer stop()

	_, err := c.ReplyRich(skinSlideshow(operator), nil)
	if err == nil || !tgbotapi.IsBadRequest(err) {
		return err
	}
	log.Printf("%s 的皮肤作为富消息发送失败，改用 Telegraph：%v", operator.Name, err)
	return replyTelegraph(c, operator)
}

// skinSlideshow 生成皮肤幻灯片的富消息内容。图片直接用图床的地址，由 Telegram 去取。
func skinSlideshow(operator model.Operator) string {
	skins := operator.Skins
	if len(skins) > tgbotapi.MaxRichMessageMedia {
		skins = skins[:tgbotapi.MaxRichMessageMedia]
	}
	var images strings.Builder
	var names []string
	for _, skin := range skins {
		images.WriteString(`<img src="` + tgbotapi.EscapeHTML(skin.Url) + `"/>`)
		if skin.Name != "" {
			names = append(names, skin.Name)
		}
	}
	caption := operator.Name + "的立绘"
	if len(names) > 0 {
		caption += "和皮肤：" + strings.Join(names, "、")
	}
	return "<tg-slideshow>" + images.String() +
		"<figcaption>" + tgbotapi.EscapeHTML(caption) + "</figcaption></tg-slideshow>"
}

// replyTelegraph 把皮肤图做成一个 Telegraph 页面（每个皮肤一个标题加一张图），回复页面链接
func replyTelegraph(c *tgbotapi.Context, operator model.Operator) error {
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
	title := operator.Name + "的皮肤"
	skinUrl, err := media.CreateTelegraphPage(content, title)
	if err != nil {
		_ = notice.Tip(c, "生成皮肤页面失败，请稍后重试。")
		return err
	}
	_, err = c.Reply(fmt.Sprintf("[%s](%s)", tgbotapi.EscapeMarkdownV2(title), skinUrl), tgbotapi.WithMarkdownV2())
	return err
}
