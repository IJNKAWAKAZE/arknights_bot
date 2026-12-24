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

// RecruitHandle 公招计算：图片附带 /recruit 命令
func RecruitHandle(c *tgbotapi.Context) error {
	photos := c.Message.Photo
	return recruit(c, lastWord(c.Message.Caption), photos[len(photos)-1].FileID)
}

// ReplyRecruitHandle 公招计算：用 /recruit 回复一张截图
func ReplyRecruitHandle(c *tgbotapi.Context) error {
	photos := c.Message.ReplyToMessage.Photo
	if len(photos) == 0 {
		_, err := c.Reply("请回复一张公招标签的截图。")
		return err
	}
	return recruit(c, lastWord(c.Message.Text), photos[len(photos)-1].FileID)
}

// lastWord 取命令的最后一段作为参数，例如 "/recruit jp" 里的 jp
func lastWord(text string) string {
	words := strings.Split(text, " ")
	return words[len(words)-1]
}

// recruit 识别截图里的公招标签，回复可能出现的干员。param 为 jp 时按日服识别
func recruit(c *tgbotapi.Context, param, fileId string) error {
	file, _, err := c.Bot.DownloadFile(fileId)
	if err != nil {
		log.Println("下载文件失败:", err)
		c.Send("下载文件失败，请稍后再试")
		return err
	}
	defer file.Close()
	lang, engine, sep := "chs", "2", "\n"
	if param == "jp" {
		lang, engine, sep = "jpn", "1", "\r\n"
	}

	results, err := media.OCR(file, lang, engine, sep)
	if err != nil {
		c.Send("识别失败请稍后再试")
	}
	if results == nil {
		log.Println("图片识别失败")
		return nil
	}

	var tags []string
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
		_, err := c.Reply("标签数量错误，请更换图片。")
		return err
	}
	stop := c.UploadingPhoto()
	defer stop()

	config.DataMu.RLock()
	recruitMissing := config.RecruitMissing
	config.DataMu.RUnlock()
	list := matchRecruit(tags, param, search.GetRecruitOperatorList(), recruitMissing)
	pic, err := render.Image("Recruit.tmpl", list, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成公招图片失败:", err)
		_, err := c.Reply(renderFailed)
		return err
	}
	_, err = c.ReplyDocument(tgbotapi.FileBytes{Bytes: pic, Name: "recruit.jpg"})
	return err
}
