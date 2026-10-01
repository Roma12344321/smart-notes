package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"strconv"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"github.com/800-lbs/smart-notes/internal/config"
)

//nolint:cyclop,funlen,errcheck,varnamelen,mnd
func main() {
	cfg, err := config.ParseMigrationConfig()
	if err != nil {
		panic(err)
	}
	logger := config.InitLogger(cfg.Logger)

	var migrationsPath string
	flag.StringVar(&migrationsPath, "path", "migrations", "Путь до папки с файлами миграций")
	flag.Parse()

	args := flag.Args()
	if len(args) < 1 {
		logger.Fatal().Msg("Использование: go run cmd/migration/main.go [up|down|force|version] [аргумент]")
	}
	command := args[0]

	dbURL := fmt.Sprintf(
		"postgres://%s:%s@%s/%s?sslmode=disable",
		cfg.Postgres.User,
		cfg.Postgres.Password,
		net.JoinHostPort(cfg.Postgres.Host, strconv.Itoa(cfg.Postgres.Port)),
		cfg.Postgres.DBName,
	)

	m, err := migrate.New("file://"+migrationsPath, dbURL)
	if err != nil {
		logger.Fatal().Err(err).Msg("Ошибка инициализации мигратора")
	}
	defer m.Close()

	handleMigrateErr := func(err error) {
		if err != nil {
			if errors.Is(err, migrate.ErrNoChange) {
				logger.Info().Msg("База данных уже в актуальном состоянии! (No changes)")

				return
			}
			logger.Fatal().Err(err).Msg("Ошибка при выполнении миграции")
		}
		logger.Info().Msg("Миграции успешно применены!")
	}

	switch command {
	case "up":
		logger.Info().Msg("Применение миграций (UP)...")
		err = m.Up()
		handleMigrateErr(err)

	case "down":
		logger.Info().Msg("Откат миграций (DOWN)...")

		err = m.Down()

		handleMigrateErr(err)

	case "force":
		if len(args) < 2 {
			logger.Fatal().Msg("Команда force требует указания версии: go run main.go force 1")
		}

		version, err := strconv.Atoi(args[1])
		if err != nil {
			logger.Fatal().Err(err).Msg("Неверный номер версии")
		}

		logger.Info().Int("version", version).Msg("Принудительная установка версии базы...")

		err = m.Force(version)
		if err != nil {
			logger.Fatal().Err(err).Msg("Ошибка force")
		}

		logger.Info().Msg("Версия успешно установлена!")

	case "version":
		version, dirty, err := m.Version()
		if err != nil {
			if errors.Is(err, migrate.ErrNilVersion) {
				logger.Info().Msg("База данных чиста (миграции не применялись).")
				return
			}

			logger.Fatal().Err(err).Msg("Ошибка получения версии")
		}

		logger.Info().
			Uint("version", version).
			Bool("dirty", dirty).
			Msg("Текущая версия БД")

	default:
		logger.Fatal().Str("command", command).Msg("Неизвестная команда. Доступны: up, down, force, version")
	}
}
