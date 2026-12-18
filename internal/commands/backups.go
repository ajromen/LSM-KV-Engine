package commands

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/core"
	"github.com/ajromen/LSM-KV-Engine/internal/enums"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

func init() {
	register(Command{Name: "list-backups", Run: listBackups, Web: true})
	register(Command{Name: "create-backup", Run: createBackup, Web: true})
	register(Command{Name: "delete-backup", Run: deleteBackup, Web: true})
	register(Command{Name: "cascade-delete-backup", Run: cascadeDeleteBackup, Web: true})
	register(Command{Name: "restore-backup", Run: restoreBackup, Web: true})
	register(Command{Name: "delete-all-backups", Run: deleteAllBackups, Web: true})
	register(Command{Name: "snapshot", Run: snapshot, Web: true})
	register(Command{Name: "get-versions", Run: getVersions, Web: true})
	register(Command{Name: "get-version", Run: getVersion, Web: true})
}

func listBackups(e *core.Engine, p []string) Result {
	if len(p) != 1 {
		return Fail("Usage: list-backups")
	}

	backups := e.GetAllBackups()
	if len(backups) == 1 {
		return Result{Text: "No backups found", Kind: KindError, Err: apperr.ErrNotFound}
	}

	return OK("%s", strings.Join(backups, "\n"))
}

func createBackup(e *core.Engine, p []string) Result {
	if len(p) > 2 {
		return Fail("Usage: create-backup [type]")
	}

	if len(p) == 1 {
		id, err := e.CreateBackup(config.GetSettings().Backup.Type)
		if err != nil {
			return FailErr("Create backup failed: ", err)
		}
		return OK("Created backup %s", id)
	}

	var backupType enums.BackupType
	switch p[1] {
	case "full":
		backupType = enums.FullBackup
	case "incremental":
		backupType = enums.IncrementalBackup
	case "checkpoint":
		backupType = enums.Checkpoint
	}

	id, err := e.CreateBackup(backupType)
	if err != nil {
		return FailErr("Create backup failed: ", err)
	}
	return OK("Created backup %s", id)
}

func deleteBackup(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: delete-backup <id>")
	}

	if err := e.DeleteBackup(p[1]); err != nil {
		return Result{
			Text: "Delete backup failed: " + err.Error() + "\nTry using cascade-delete-backup",
			Kind: KindError,
			Err:  err,
		}
	}

	return OK("Deleted backup %s", p[1])
}

func cascadeDeleteBackup(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: cascade-delete-backup <id>")
	}

	if err := e.CascadeDeleteBackup(p[1]); err != nil {
		return FailErr("Cascade delete backup failed: ", err)
	}
	return OK("Cascade deleted backup successful %s", p[1])
}

func restoreBackup(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: restore-backup <id>")
	}

	if err := e.RestoreFromBackup(p[1]); err != nil {
		return FailErr("Restore unsuccessful: ", err)
	}
	return OK("Restore successful")
}

func deleteAllBackups(e *core.Engine, p []string) Result {
	if len(p) != 1 {
		return Fail("Usage: delete-all-backups")
	}

	if err := e.DeleteAllBackups(); err != nil {
		return FailErr("Delete all backups failed: ", err)
	}
	return OK("Delete all backups successful")
}

func snapshot(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: snapshot <key>")
	}
	e.Snapshot([]byte(p[1]))
	return OK("Snapshot: key '%s' will now retain all versions", p[1])
}

func getVersions(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: get-versions <key>")
	}
	key := p[1]
	versions, err := e.GetVersions([]byte(key))
	if err != nil {
		return FailErr("GetVersions: ", err)
	}
	if len(versions) == 0 {
		return Result{
			Text: fmt.Sprintf("No versions found for key '%s'", key),
			Kind: KindError,
			Err:  apperr.ErrNotFound,
		}
	}
	lines := make([]string, len(versions))
	for i, v := range versions {
		label := "current"
		if i > 0 {
			label = fmt.Sprintf("v-%d", i)
		}
		lines[i] = fmt.Sprintf("[%s] %s", label, v)
	}
	return OK("%s", strings.Join(lines, "\n"))
}

func getVersion(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: get-version <key> <version>")
	}
	key := p[1]
	n, err := strconv.Atoi(p[2])
	if err != nil || n < 0 {
		return Fail("Version must be a non-negative integer (0 = current)")
	}
	value, found, err := e.GetVersion([]byte(key), n)
	if err != nil {
		return FailErr("GetVersion: ", err)
	}
	if !found {
		return Result{
			Text: fmt.Sprintf("Version %d not found for key '%s'", n, key),
			Kind: KindError,
			Err:  apperr.ErrNotFound,
		}
	}
	return OK("%s", value)
}
