package models

import "time"

type Url struct {
	Id       uint   `gorm:"primaryKey"`
	Long_url string `gorm:"type:text;not null"`
	// Binary collation keeps short urls case sensitive (aBc1234 != abc1234),
	// and the unique index makes lookups fast and blocks duplicates.
	Short_url   string `gorm:"type:varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;not null;uniqueIndex"`
	Is_used     bool
	Expire_date time.Time `gorm:"index"`
}
