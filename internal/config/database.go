package config

import (
	"database/sql"
	"fmt"
	"log"
	"regexp"

	"lms-arya-backend/internal/models"

	_ "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var validDBName = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// InitDB ensures the target MySQL database exists, connects via GORM, and runs idempotent AutoMigrate.
func InitDB(cfg *Config) (*gorm.DB, error) {
	if !validDBName.MatchString(cfg.DBName) {
		return nil, fmt.Errorf("invalid DB_NAME %q: only alphanumeric and underscore characters are allowed", cfg.DBName)
	}

	// 1. Ensure database exists without duplicating it.
	sqlDB, err := sql.Open("mysql", cfg.ServerDSN())
	if err != nil {
		return nil, fmt.Errorf("open mysql server connection: %w", err)
	}
	defer sqlDB.Close()

	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("ping mysql server: %w", err)
	}

	createSQL := fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
		cfg.DBName,
	)
	if _, err := sqlDB.Exec(createSQL); err != nil {
		return nil, fmt.Errorf("create database if not exists: %w", err)
	}

	// 2. Connect GORM to the target database.
	db, err := gorm.Open(mysql.Open(cfg.DatabaseDSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("connect gorm to %s: %w", cfg.DBName, err)
	}

	// 3. Idempotent AutoMigrate: only creates missing tables/columns/indexes.
	if err := db.AutoMigrate(
		&models.User{},
		&models.Major{},
		&models.Class{},
		&models.GuruProfile{},
		&models.SiswaProfile{},
		&models.Subject{},
		&models.TeachingAssignment{},
		&models.Material{},
		&models.Assessment{},
		&models.Question{},
		&models.Submission{},
		&models.SubmissionAnswer{},
	); err != nil {
		return nil, fmt.Errorf("auto migrate tables: %w", err)
	}

	log.Printf("MySQL connected & auto-migrated (%s)", cfg.DBName)
	return db, nil
}
