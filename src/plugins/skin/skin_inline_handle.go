package skin

import (
	"arknights_bot/utils/search"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

// InlineSkin 内联搜索干员，选中后发出 /skin 命令
func InlineSkin(c *tgbotapi.Context) error {
	_, name, _ := strings.Cut(c.InlineQuery.Query, "皮肤-")
	var results []interface{}
	for _, operator := range search.GetOperatorsByName(name) {
		id, _ := gonanoid.New(32)
		results = append(results, tgbotapi.InlineQueryResultArticle{
			ID:                  id,
			Type:                "article",
			Title:               operator.Name,
			Description:         "查询" + operator.Name,
			ThumbURL:            operator.ThumbURL,
			InputMessageContent: tgbotapi.InputTextMessageContent{Text: "/skin " + operator.Name},
		})
	}
	return c.AnswerInline(results...)
}
