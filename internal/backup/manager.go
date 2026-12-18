package backup

import (
	"fmt"
	"path"

	"github.com/ajromen/LSM-KV-Engine/internal/block"
	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/enums"
	"github.com/ajromen/LSM-KV-Engine/internal/sstable"
	"github.com/ajromen/LSM-KV-Engine/internal/wal"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

type BackupManager struct {
	Backups    map[string]*IBackup
	Manifest   *BackupManifest
	LastBackup *IBackup
}

func NewBackupManager() (*BackupManager, error) {
	settings := config.GetSettings()
	mainDir := path.Join(settings.SavePath, settings.Backup.SaveDirectory)
	manifest, err := NewBackupManifest(mainDir)
	if err != nil {
		return nil, err
	}
	backupManager := &BackupManager{
		Manifest: manifest,
		Backups:  make(map[string]*IBackup),
	}

	err = backupManager.restoreManagerFromManifest()
	if err != nil {
		return nil, err
	}

	return backupManager, nil
}

func (bm *BackupManager) restoreManagerFromManifest() error {
	for _, entry := range bm.Manifest.Backups {
		var backup IBackup
		var err error
		switch entry.Type {
		case enums.FullBackup:
			backup, err = NewFullBackup(&entry.BackupDirectory)
		case enums.IncrementalBackup:
			backup, err = NewIncrementalBackup(&entry.BackupDirectory, nil)
		case enums.Checkpoint:
			backup, err = NewCheckpoint(&entry.BackupDirectory)
		default:
			return apperr.New(apperr.CodeInvalidArgument, "backup.load", "unknown backup type: %d", entry.Type)
		}
		if err != nil {
			return err
		}
		b := backup
		bm.Backups[b.GetId()] = &b
		bm.LastBackup = &b
	}

	for _, backup := range bm.Backups {
		info := (*backup).GetInfo()
		if info.BaseId != "" {
			base := bm.GetById(info.BaseId)
			if base != nil {
				info.Base = base
			}
		}
	}
	return nil
}

func (bm *BackupManager) CreateBackup(manifest sstable.Manifest, walManifest wal.WALManifest, backupType enums.BackupType) (string, error) {
	var backup IBackup
	var err error
	switch backupType {
	case enums.IncrementalBackup:
		if bm.LastBackup == nil {
			backup, err = NewFullBackup(nil)
			break
		}
		backup, err = NewIncrementalBackup(nil, bm.LastBackup)
	case enums.FullBackup:
		backup, err = NewFullBackup(nil)
	case enums.Checkpoint:
		backup, err = NewCheckpoint(nil)
	default:
		return "", apperr.New(apperr.CodeInvalidArgument, "backup.create", "unknown backup type: %d", backupType)
	}
	if err != nil {
		return "", err
	}
	err = backup.Backup(manifest, walManifest)
	if err != nil {
		return "", err
	}
	err = bm.addBackup(backup)
	if err != nil {
		return "", err
	}
	return backup.GetId(), nil
}

func (bm *BackupManager) addBackup(backup IBackup) error {
	b := backup
	bm.Backups[b.GetId()] = &b

	if backup.GetInfo().Type != enums.Checkpoint {
		bm.LastBackup = &b
	}

	return bm.Manifest.AddBackup(b.GetInfo())
}

func (bm *BackupManager) GetById(id string) *IBackup {
	backup, ok := bm.Backups[id]
	if !ok {
		return nil
	}
	_ = backup
	b := bm.Backups[id]
	return b
}

func (bm *BackupManager) GetAll() []BackupInfo {
	var backups []BackupInfo
	for _, backup := range bm.Backups {
		backups = append(backups, *(*backup).GetInfo())
	}
	return backups
}

func (bm *BackupManager) DeleteBackup(id string) error {
	backup, ok := bm.Backups[id]
	if !ok {
		return fmt.Errorf("cannot delete: backup %s doesnt exist", id)
	}
	for _, b := range bm.Backups {
		if (*b).GetInfo().BaseId == id {
			return fmt.Errorf("cannot delete: backup %s depends on it", (*b).GetInfo().Id)
		}
	}
	err := block.DeleteDirectory((*backup).GetInfo().SaveDirectory)
	if err != nil {
		return err
	}
	delete(bm.Backups, id)
	return bm.Manifest.RemoveBackup((*backup).GetInfo().SaveDirectory)
}

func (bm *BackupManager) RestoreFrom(backup *IBackup, toDirectory string) error {
	err := (*backup).Restore(toDirectory)
	if err != nil {
		return err
	}
	return nil
}

func (bm *BackupManager) CascadeDelete(id string) error {
	backup, ok := bm.Backups[id]
	if !ok {
		return fmt.Errorf("cannot delete: backup %s doesnt exist", id)
	}

	var childIds []string
	for _, b := range bm.Backups {
		if (*b).GetInfo().BaseId == id {
			childIds = append(childIds, (*b).GetInfo().Id)
		}
	}

	delete(bm.Backups, id)

	for _, childId := range childIds {
		if err := bm.CascadeDelete(childId); err != nil {
			return err
		}
	}

	err := block.DeleteDirectory((*backup).GetInfo().SaveDirectory)
	if err != nil {
		return err
	}
	return bm.Manifest.RemoveBackup((*backup).GetInfo().SaveDirectory)
}

func (bm *BackupManager) DeleteAllBackups() error {
	settings := config.GetSettings()
	mainDir := path.Join(settings.SavePath, settings.Backup.SaveDirectory)

	err := block.DeleteDirectory(mainDir)
	if err != nil {
		return err
	}

	manifest, err := NewBackupManifest(mainDir)
	if err != nil {
		return err
	}

	bm.Backups = make(map[string]*IBackup)
	bm.Manifest = manifest
	bm.LastBackup = nil
	return nil
}
