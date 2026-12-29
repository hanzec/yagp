package service

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"yagp/internal/buildinfo"
	"yagp/internal/dto"
	bizerrors "yagp/internal/errors"
	"yagp/internal/model"
	"yagp/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestSystemSettingsRoundTripAndPublicProjection(t *testing.T) {
	db := newServiceTestDB(t)
	loadServiceConfig(t, "host: panel.test\nreport:\n  listen: ':39101'\n")
	settings := NewSystemConfigService(repository.NewSystemConfigRepository(db))
	defaults, err := settings.GetConfig()
	requireServiceError(t, err, nil)
	if defaults.Config.SiteTitle != "yagp" || defaults.Log.Level != "info" || defaults.Log.RetentionDays != 7 {
		t.Fatalf("default system settings = %+v", defaults)
	}
	request := &dto.UpdateSystemConfigReq{
		Email:  dto.EmailConfig{Host: "mail.test", Port: 587, Username: "account", Password: "test-password", FromEmail: "sender@example.test"},
		Config: dto.PanelSettings{SiteTitle: "Edge operations", LogoURL: "/logo.svg", Copyright: "2026"},
		Log:    dto.LogConfig{RetentionDays: 21, Level: "warn"},
		Backup: dto.BackupConfig{AutoBackup: true, RetentionCount: 3},
	}
	requireServiceError(t, settings.UpdateConfig(request), nil)
	updated, err := settings.GetConfig()
	requireServiceError(t, err, nil)
	want := dto.SystemConfigResp{
		Email: request.Email, Config: request.Config, Log: request.Log,
		Backup: dto.BackupConfigResp{BackupConfig: request.Backup},
	}
	if *updated != want {
		t.Fatal("saved system settings do not match the request")
	}
	public, err := settings.GetPublicConfig()
	requireServiceError(t, err, nil)
	wantPublic := dto.PublicSystemConfigResp{
		PanelSettings: want.Config,
		Host:          "panel.test",
		Version:       buildinfo.Version,
	}
	if *public != wantPublic {
		t.Fatalf("public settings = %+v", public)
	}
	loadServiceConfig(t, "host: panel.test\n")
	public, err = settings.GetPublicConfig()
	requireServiceError(t, err, nil)
	if public.Host != "" {
		t.Fatal("advertised a registration host with reporting disabled")
	}

	requireServiceError(t, db.Migrator().DropTable(&model.SystemConfig{}), nil)
	_, readErr := settings.GetConfig()
	_, publicErr := settings.GetPublicConfig()
	updateErr := settings.UpdateConfig(request)
	for _, err := range []error{readErr, publicErr, updateErr} {
		if err == nil || !strings.Contains(err.Error(), "no such table") {
			t.Fatalf("settings database error = %v", err)
		}
	}
}

func TestBarkSettingsRejectInvalidAndFailedUpdates(t *testing.T) {
	db := newServiceTestDB(t)
	settings := NewSystemConfigService(repository.NewSystemConfigRepository(db))
	req := dto.UpdateSystemConfigReq{
		Bark:   &dto.BarkConfig{ServerURL: " https://bark.example.test/notify ", DeviceKey: " test-key "},
		Config: dto.PanelSettings{SiteTitle: "Existing panel"},
	}
	requireServiceError(t, settings.UpdateConfig(&req), nil)
	before, err := settings.GetConfig()
	requireServiceError(t, err, nil)
	if want := (dto.BarkConfig{ServerURL: "https://bark.example.test/notify", DeviceKey: "test-key"}); before.Bark != want {
		t.Fatalf("Bark settings were not normalized: %+v", before.Bark)
	}

	req.Bark = &dto.BarkConfig{ServerURL: "https://bark.example.test/other"}
	req.Config.SiteTitle = "Rejected panel"
	requireServiceError(t, settings.UpdateConfig(&req), bizerrors.ErrBarkConfigIncomplete)
	after, err := settings.GetConfig()
	requireServiceError(t, err, nil)
	if *after != *before {
		t.Fatal("invalid Bark settings changed the saved configuration")
	}

	requireServiceError(t, db.Exec(`CREATE TRIGGER reject_bark_settings
		BEFORE UPDATE ON system_configs
		BEGIN SELECT RAISE(ABORT, 'settings write failed'); END`).Error, nil)
	req.Bark = &dto.BarkConfig{}
	requireServiceError(t, settings.UpdateConfig(&req), bizerrors.ErrOperationFailed)
	after, err = settings.GetConfig()
	requireServiceError(t, err, nil)
	if *after != *before {
		t.Fatal("failed Bark write changed the saved configuration")
	}
}

func TestBackupCreatesReadableSnapshotAndAppliesRetention(t *testing.T) {
	t.Chdir(t.TempDir())
	db := newServiceTestDB(t)
	loadServiceConfig(t, "database:\n  path: live.db\n")
	saveServiceFixtures(t, db, &model.GostNode{Name: "saved node", Port: 39000})
	repo := repository.NewSystemConfigRepository(db)
	settings, err := repo.Get()
	requireServiceError(t, err, nil)
	settings.AutoBackup, settings.BackupRetentionCount = true, 1
	requireServiceError(t, repo.Update(settings), nil)
	requireServiceError(t, os.Mkdir("backups", 0o700), nil)
	old := filepath.Join("backups", "gost_panel_19990101_000000.db")
	other := filepath.Join("backups", "gost_panel_manual.db")
	for _, path := range []string{old, other} {
		requireServiceError(t, os.WriteFile(path, []byte("old file"), 0o600), nil)
	}
	synctest.Test(t, func(t *testing.T) {
		today := "gost_panel_" + time.Now().Format("20060102")
		excluded := []string{
			filepath.Join("backups", "."+today+"_235959-123.tmp"),
			filepath.Join("backups", today+"_notes.db"),
			filepath.Join("backups", today+"_250000.db"),
			filepath.Join("backups", today+"_111111.000000001.db"),
			filepath.Join("backups", today+"_111111.000000001-note.db"),
		}
		for _, path := range excluded {
			requireServiceError(t, os.WriteFile(path, []byte("other file"), 0o600), nil)
		}
		link := filepath.Join("backups", today+"_111111.db")
		requireServiceError(t, os.Symlink(filepath.Base(other), link), nil)
		dir := filepath.Join("backups", today+"_222222.db")
		requireServiceError(t, os.Mkdir(dir, 0o700), nil)
		backup := NewBackupService(db)
		if !backup.Supported() {
			t.Fatal("SQLite backups should be supported")
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go backup.Run(ctx)
		synctest.Wait()
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatalf("retention left an older backup: %v", err)
		}
		pattern := filepath.Join("backups", today+"_??????.?????????-[0-9]*.db")
		files, err := filepath.Glob(pattern)
		requireServiceError(t, err, nil)
		if len(files) != 1 {
			t.Fatalf("backup files after retention = %v", files)
		}
		snapshot, err := gorm.Open(sqlite.Open(files[0]), &gorm.Config{})
		requireServiceError(t, err, nil)
		snapshotDB, err := snapshot.DB()
		requireServiceError(t, err, nil)
		defer snapshotDB.Close()
		var saved model.GostNode
		requireServiceError(t, snapshot.First(&saved).Error, nil)
		if saved.Name != "saved node" {
			t.Fatalf("snapshot node name = %q", saved.Name)
		}
		for _, path := range append(excluded, other, link, dir) {
			if _, err := os.Lstat(path); err != nil {
				t.Fatalf("retention touched excluded file %s: %v", path, err)
			}
		}
		backup.processAutoBackup(t.Context())
		sameFiles, err := filepath.Glob(pattern)
		requireServiceError(t, err, nil)
		if !reflect.DeepEqual(files, sameFiles) {
			t.Fatalf("same-day auto backup created extra files: %v", sameFiles)
		}
	})
}

func TestBackupDirectoryFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg := loadServiceConfig(t, "database:\n  path: live.db\n")
	service := NewBackupService(newServiceTestDB(t))
	cfg.Database.Path = ""
	requireServiceError(t, service.CreateBackup(t.Context()), bizerrors.ErrDBPathNotConfigured)
	cfg.Database.Path = "live.db"
	service.processAutoBackup(t.Context())
	if _, err := os.Stat("backups"); !os.IsNotExist(err) {
		t.Fatalf("disabled auto backup touched the disk: %v", err)
	}
	repo := repository.NewSystemConfigRepository(service.db)
	settings, err := repo.Get()
	requireServiceError(t, err, nil)
	settings.AutoBackup, settings.BackupRetentionCount = true, 1
	requireServiceError(t, repo.Update(settings), nil)
	cleanOldBackups(t.Context(), "not-created", 0)
	cleanOldBackups(t.Context(), "not-created", 1)
	requireServiceError(t, os.WriteFile("backups", []byte("not a directory"), 0o600), nil)
	requireServiceError(t, service.CreateBackup(t.Context()), bizerrors.ErrBackupDirCreateFailed)
	service.processAutoBackup(t.Context())
}

func TestBackupFailsWhenDatabaseCannotBeSnapshotted(t *testing.T) {
	t.Chdir(t.TempDir())
	loadServiceConfig(t, "database:\n  path: missing-source.db\n")
	db := newServiceTestDB(t)
	// SQLite refuses VACUUM in a transaction. A failed snapshot must not publish a file.
	requireServiceError(t, db.Exec("BEGIN").Error, nil)
	defer db.Exec("ROLLBACK")
	service := NewBackupService(db)
	requireServiceError(t, service.CreateBackup(t.Context()), bizerrors.ErrBackupFailed)
	files, err := os.ReadDir("backups")
	requireServiceError(t, err, nil)
	if len(files) != 0 {
		t.Fatalf("failed backup left files: %v", files)
	}
}

func TestSendTestEmailRejectsIncompleteConfig(t *testing.T) {
	settings := &SystemConfigService{}
	requireServiceError(t, settings.SendTestEmail(t.Context(), &dto.EmailConfig{}, ""), bizerrors.ErrSMTPConfigIncomplete)
}
