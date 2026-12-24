package system

import (
	"arknights_bot/config"
	"arknights_bot/utils/media"
	"arknights_bot/utils/render"
	"arknights_bot/utils/search"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"strings"
)

func RecruitHandle(c *tgbotapi.Context) error {
	update := c.Update
	chatId := update.Message.Chat.ID
	messageId := update.Message.MessageID
	caption := strings.Split(update.Message.Caption, " ")
	param := caption[len(caption)-1]
	photos := update.Message.Photo
	return recruit(chatId, messageId, param, photos[len(photos)-1].FileID)
}

func ReplyRecruitHandle(c *tgbotapi.Context) error {
	update := c.Update
	chatId := update.Message.Chat.ID
	messageId := update.Message.MessageID
	text := strings.Split(update.Message.Text, " ")
	param := text[len(text)-1]
	photos := update.Message.ReplyToMessage.Photo
	if len(photos) == 0 {
		_, err := config.Arknights.ReplyText(chatId, messageId, "请回复一张公招标签的截图。")
		return err
	}
	return recruit(chatId, messageId, param, photos[len(photos)-1].FileID)
}

func recruit(chatId int64, messageId int64, param, fileId string) error {
	var tags []string
	file, _, err := config.Arknights.DownloadFile(fileId)
	if err != nil {
		log.Println("下载文件失败:", err)
		config.Arknights.SendText(chatId, "下载文件失败，请稍后再试")
		return err
	}
	defer file.Close()
	lang, engine, sep := "chs", "2", "\n"
	if param == "jp" {
		lang, engine, sep = "jpn", "1", "\r\n"
	}

	results, err := media.OCR(file, lang, engine, sep)
	if err != nil {
		config.Arknights.SendText(chatId, "识别失败请稍后再试")
	}
	if results == nil {
		log.Println("图片识别失败")
		return nil
	}
	config.DataMu.RLock()
	recruitTagMap := config.RecruitTagMap
	config.DataMu.RUnlock()
	for _, result := range results {
		if tag := recruitTagMap[result]; tag != "" {
			log.Println(tag)
			tags = append(tags, tag)
		}
	}
	if len(tags) != 5 {
		_, err := config.Arknights.ReplyText(chatId, messageId, "标签数量错误，请更换图片。")
		if err != nil {
			return err
		}
		return nil
	}
	_, _ = config.Arknights.SendChatAction(chatId, "upload_photo")

	config.DataMu.RLock()
	recruitMissing := config.RecruitMissing
	config.DataMu.RUnlock()
	list := matchRecruit(tags, param, search.GetRecruitOperatorList(), recruitMissing)
	pic, err := render.Image("Recruit.tmpl", list, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成公招图片失败:", err)
		_, err := config.Arknights.ReplyText(chatId, messageId, renderFailed)
		if err != nil {
			return err
		}
		return nil
	}
	sendDocument := tgbotapi.NewDocument(chatId, tgbotapi.FileBytes{Bytes: pic, Name: "recruit.jpg"})
	sendDocument.ReplyToMessageID = messageId
	_, err = config.Arknights.Send(sendDocument)
	if err != nil {
		return err
	}
	return nil
}
