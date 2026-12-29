package database

import (
	"embed"
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Connect(url string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{
		TranslateError: true,
		// Sem parâmetros nos logs: evita escrever hashes e dados de cartões.
		Logger: logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
			SlowThreshold: 500 * time.Millisecond, LogLevel: logger.Error,
			IgnoreRecordNotFoundError: true, ParameterizedQueries: true,
		}),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(40)
	sqlDB.SetMaxIdleConns(20)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

// Migrate aplica, uma única vez e por ordem, os ficheiros em migrations/.
func Migrate(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// Impede que duas instâncias migrem ao mesmo tempo.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(724501)").Error; err != nil {
			return err
		}
		if !tx.Migrator().HasTable("schema_migrations") {
			if tx.Migrator().HasTable("transactions") || tx.Migrator().HasTable("users") {
				return errors.New("esta base de dados tem a estrutura antiga; use uma base de dados nova e vazia (nada foi alterado)")
			}
			if err := tx.Exec("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())").Error; err != nil {
				return err
			}
		}
		files, err := migrations.ReadDir("migrations")
		if err != nil {
			return err
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })
		for _, f := range files {
			var n int64
			if err := tx.Table("schema_migrations").Where("name = ?", f.Name()).Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				continue
			}
			body, err := migrations.ReadFile("migrations/" + f.Name())
			if err != nil {
				return err
			}
			if err := tx.Exec(string(body)).Error; err != nil {
				return fmt.Errorf("migração %s: %w", f.Name(), err)
			}
			if err := tx.Exec("INSERT INTO schema_migrations (name) VALUES (?)", f.Name()).Error; err != nil {
				return err
			}
			log.Printf("Migração aplicada: %s", f.Name())
		}
		return nil
	})
}
