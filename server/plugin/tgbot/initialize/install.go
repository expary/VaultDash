package initialize

import "gorm.io/gorm"

// Install 在同一事务中注册菜单、API 和角色权限。
func Install(db *gorm.DB) error {
	if err := Gorm(db); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := Menu(tx); err != nil {
			return err
		}
		return Api(tx)
	})
}
