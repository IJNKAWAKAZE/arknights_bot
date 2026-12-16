package repo

import "arknights_bot/config"

// first 查询一行，没有结果时 found 为 false
func first[T any](query string, args ...any) (value T, found bool, err error) {
	res := config.DBEngine.Raw(query, args...).Scan(&value)
	return value, res.Error == nil && res.RowsAffected > 0, res.Error
}

// list 查询多行
func list[T any](query string, args ...any) (values []T, err error) {
	err = config.DBEngine.Raw(query, args...).Scan(&values).Error
	return values, err
}

func insert(table string, value any) error {
	return config.DBEngine.Table(table).Create(value).Error
}

func exec(query string, args ...any) error {
	return config.DBEngine.Exec(query, args...).Error
}
