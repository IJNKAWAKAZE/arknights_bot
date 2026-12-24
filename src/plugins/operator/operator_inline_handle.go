package operator

import (
	"arknights_bot/utils/search"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

// InlineOperator 内联搜索干员，选中后发出 /operator 命令
func InlineOperator(c *tgbotapi.Context) error {
	_, name, _ := strings.Cut(c.InlineQuery.Query, "干员-")
	var results []interface{}
	for _, operator := range search.GetOperatorsByName(name) {
		id, _ := gonanoid.New(32)
		results = append(results, tgbotapi.InlineQueryResultArticle{
			ID:                  id,
			Type:                "article",
			Title:               operator.Name,
			Description:         "查询" + operator.Name,
			ThumbURL:            operator.ThumbURL,
			InputMessageContent: tgbotapi.InputTextMessageContent{Text: "/operator " + operator.Name},
		})
	}
	return c.AnswerInline(results...)
}
