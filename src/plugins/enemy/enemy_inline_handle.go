package enemy

import (
	"arknights_bot/utils/search"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

// InlineEnemy 内联搜索敌人，选中后发出 /enemy 命令
func InlineEnemy(c *tgbotapi.Context) error {
	_, name, _ := strings.Cut(c.InlineQuery.Query, "敌人-")
	var results []interface{}
	for enemy, thumb := range search.GetEnemiesByName(name) {
		id, _ := gonanoid.New(32)
		results = append(results, tgbotapi.InlineQueryResultArticle{
			ID:                  id,
			Type:                "article",
			Title:               enemy,
			Description:         "查询" + enemy,
			ThumbURL:            thumb,
			InputMessageContent: tgbotapi.InputTextMessageContent{Text: "/enemy " + enemy},
		})
	}
	return c.AnswerInline(results...)
}
