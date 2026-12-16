package player

import (
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/xuri/excelize/v2"
	"log"
	"time"
)

// ExportGachaHandle 导出抽卡记录
var ExportGachaHandle = command{
	prompt: "请选择要导出的角色",
	run:    exportGacha,
}.handle

func exportGacha(q *query) error {
	records, err := repo.GetUserGacha(q.Account.UserNumber, q.UID)
	if err := checkDB(err); err != nil {
		return q.replyLoadError(err)
	}
	if len(records) == 0 {
		_, err := q.Send("不存在抽卡记录！")
		return err
	}
	_, _ = q.API().SendChatAction(q.ChatID(), "upload_document")

	data, err := gachaWorkbook(records)
	if err != nil {
		log.Println("生成抽卡记录文件失败:", err)
		_, err = q.Send("生成文件失败！")
		return err
	}
	fileName := time.Now().Format("2006-01-02") + ".xlsx"
	_, err = q.SendDocument(tgbotapi.FileBytes{Bytes: data, Name: fileName}, tgbotapi.WithCaption("抽卡记录导出成功！"))
	return err
}

// gachaWorkbook 直接在内存中生成表格，不写临时文件，避免同时导出的用户互相覆盖
func gachaWorkbook(records []model.UserGacha) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetRow("Sheet1", "A1", &[]interface{}{"卡池", "干员", "星级", "New", "时间"}); err != nil {
		return nil, err
	}
	if err := f.SetColWidth("Sheet1", "A", "E", 18); err != nil {
		return nil, err
	}
	for i, r := range records {
		row := []interface{}{r.PoolName, r.CharName, r.Rarity + 1, r.IsNew, time.Unix(r.Ts, 0).Format("2006-01-02 15:04:05")}
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+2), &row); err != nil {
			return nil, err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
