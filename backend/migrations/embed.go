package migrations

import (
	"embed"
	"gorm.io/gorm"
)

//go:embed *.sql
var Files embed.FS

func Run(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(92712344)").Error; err != nil {
			return err
		}
		if err := tx.Exec("CREATE TABLE IF NOT EXISTS schema_migrations(version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())").Error; err != nil {
			return err
		}
		files, e := Files.ReadDir(".")
		if e != nil {
			return e
		}
		for _, f := range files {
			var n int64
			if e = tx.Table("schema_migrations").Where("version=?", f.Name()).Count(&n).Error; e != nil {
				return e
			}
			if n != 0 {
				continue
			}
			b, e := Files.ReadFile(f.Name())
			if e != nil {
				return e
			}
			if e = tx.Exec(string(b)).Error; e != nil {
				return e
			}
			if e = tx.Exec("INSERT INTO schema_migrations(version) VALUES(?)", f.Name()).Error; e != nil {
				return e
			}
		}
		return nil
	})
}
