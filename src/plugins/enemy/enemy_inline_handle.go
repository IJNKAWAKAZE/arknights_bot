package enemy

import (
	"arknights_bot/config"
	"arknights_bot/utils/search"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"strings"
)

func InlineEnemy(c *tgbotapi.Context) error {
	update := c.Update
	_, name, _ := strings.Cut(update.InlineQuery.Query, "敌人-")
	enemyList := search.GetEnemiesByName(name)
	var inlineQueryResults []interface{}
	for k, v := range enemyList {
		id, _ := gonanoid.New(32)
		queryResult := tgbotapi.InlineQueryResultArticle{
			ID:          id,
			Type:        "article",
			Title:       k,
			Description: "查询" + k,
			ThumbURL:    v,
			InputMessageContent: tgbotapi.InputTextMessageContent{
				Text: "/enemy " + k,
			},
		}
		inlineQueryResults = append(inlineQueryResults, queryResult)
	}
	answerInlineQuery := tgbotapi.InlineConfig{
		InlineQueryID: update.InlineQuery.ID,
		Results:       inlineQueryResults,
		CacheTime:     0,
	}
	config.Arknights.Send(answerInlineQuery)
	return nil
}
