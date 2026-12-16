package player

import (
	"arknights_bot/internal/testkit"
	"strings"
	"testing"
)

const gachaFile = `{"1700000000":{"p":"池子","c":[["甲",5,1],["乙",3,0]]},"1700000001":{"p":"池子","c":[["丙",4,0]]}}`

func importFile(t *testing.T, raw string, existing ...int64) (*testkit.DB, error) {
	db := testkit.NewDB(t, func(string, []any) ([]testkit.Row, error) {
		var rows []testkit.Row
		for _, ts := range existing {
			rows = append(rows, testkit.Row{"ts": ts})
		}
		return rows, nil
	})
	data, err := parseGachaFile([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return db, addGacha(data, 7, "100", "U")
}

func TestImportSkipsExisting(t *testing.T) {
	db, err := importFile(t, gachaFile, 1700000001000)
	if err != nil {
		t.Fatal(err)
	}
	execs := db.Execs()
	if strings.Count(execs, "INSERT") != 1 || !strings.Contains(execs, "甲") || !strings.Contains(execs, "乙") || strings.Contains(execs, "丙") {
		t.Errorf("应只导入没有的记录: %s", execs)
	}
}

// 文件里有一条格式错误时，什么都不应写入
func TestImportBadRecordWritesNothing(t *testing.T) {
	db, err := importFile(t, `{"1700000000":{"p":"池子","c":[["甲",5,1]]},"1700000001":{"p":"池子","c":[["丙"]]}}`)
	if err == nil || db.Execs() != "" {
		t.Errorf("err=%v 写入=%q", err, db.Execs())
	}
}
