package skin

import (
	"arknights_bot/config"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/model"
	"arknights_bot/utils/search"
	"log"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// SkinHandle 干员皮肤查询：把全部立绘和皮肤放在一条富消息里，以幻灯片显示。
// Telegram 不接受富消息时，改成用相册发送。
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
	log.Printf("%s 的皮肤作为富消息发送失败，改用相册：%v", operator.Name, err)
	return replyAlbum(c, operator)
}

// skinSlideshow 生成皮肤幻灯片的富消息内容。图片直接用图床的地址，由 Telegram 去取。
func skinSlideshow(operator model.Operator) string {
	skins := operator.Skins
	if len(skins) > tgbotapi.MaxRichMessageMedia {
		skins = skins[:tgbotapi.MaxRichMessageMedia]
	}
	var images strings.Builder
	for _, skin := range skins {
		images.WriteString(`<img src="` + tgbotapi.EscapeHTML(skin.Url) + `"/>`)
	}
	return "<tg-slideshow>" + images.String() +
		"<figcaption>" + tgbotapi.EscapeHTML(skinCaption(operator)) + "</figcaption></tg-slideshow>"
}

// skinCaption 是图片下面的说明：干员名和各个皮肤的名字
func skinCaption(operator model.Operator) string {
	var names []string
	for _, skin := range operator.Skins {
		if skin.Name != "" {
			names = append(names, skin.Name)
		}
	}
	caption := operator.Name + "的立绘"
	if len(names) > 0 {
		caption += "和皮肤：" + strings.Join(names, "、")
	}
	return caption
}

// replyAlbum 把立绘和皮肤作为相册发送，超过十张时 SDK 会自动拆成几个相册
func replyAlbum(c *tgbotapi.Context, operator model.Operator) error {
	var files []tgbotapi.RequestFileData
	for _, skin := range operator.Skins {
		files = append(files, tgbotapi.FileURL(skin.Url))
	}
	if _, err := c.ReplyAlbum(files, tgbotapi.WithCaption(skinCaption(operator))); err != nil {
		_ = notice.Tip(c, "发送皮肤图片失败，请稍后重试。")
		return err
	}
	return nil
}
