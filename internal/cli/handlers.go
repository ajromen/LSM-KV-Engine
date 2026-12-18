package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

func handlePut(engine *core.Engine, parts []string) {
	if len(parts) < 3 || len(parts) > 4 {
		PrintError(fmt.Sprint("Usage: put <key> <value> [ttl]"))
		return
	}

	key := parts[1]
	value := parts[2]

	if len(parts) == 4 {
		ttl, err := parseTTL(parts[3])
		if err != nil {
			PrintError(fmt.Sprint("TTL must be a number"))
			return
		}
		if err := engine.PutWithTTL([]byte(key), []byte(value), ttl); err != nil {
			PrintError(fmt.Sprint("Put:", err))
			return
		}
	} else {
		if err := engine.Put([]byte(key), []byte(value)); err != nil {
			PrintError(fmt.Sprint("Put:", err))
			return
		}
	}

	PrintSuccess(fmt.Sprint("Put: ", key, " OK"))
}

func handleGet(engine *core.Engine, parts []string) {
	if len(parts) != 2 {
		PrintError(fmt.Sprint("Usage: get <key>"))
		return
	}
	key := parts[1]
	value, found, err := engine.Get([]byte(key))
	if err != nil {
		PrintError(fmt.Sprint("Get:", err))
		return
	}
	if !found {
		PrintError(fmt.Sprint("Get: key '" + key + "' not found"))
		return
	}
	PrintSuccess(fmt.Sprint(string(value)))
}

func handleDelete(engine *core.Engine, parts []string) {
	if len(parts) != 2 {
		PrintError(fmt.Sprint("Usage: delete <key>"))
		return
	}
	key := parts[1]
	if err := engine.Delete([]byte(key)); err != nil {
		PrintError(fmt.Sprint("Delete:", err))
		return
	}

	PrintSuccess(fmt.Sprint("Delete: ", key, " OK"))
}

func handleRangeDel(engine *core.Engine, parts []string) {
	if len(parts) != 3 {
		PrintError(fmt.Sprint("Usage: del-range <key1> <key2>"))
		return
	}
	startKey := parts[1]
	endKey := parts[2]
	if err := engine.RangeDelete([]byte(startKey), []byte(endKey)); err != nil {
		PrintError(fmt.Sprint("RangeDel:", err))
		return
	}
	PrintSuccess(fmt.Sprint("RangeDel: ", startKey, endKey, " OK"))
}

func handleClear(engine *core.Engine, parts []string) {
	if len(parts) != 1 {
		PrintError(fmt.Sprint("Usage: clear-all"))
		return
	}
	fmt.Print(red + "DELETE ALL DATA? (yes/N): " + reset)
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(answer)
	if answer != "yes" {
		PrintError(fmt.Sprint("Aborted."))
		return
	}
	if err := engine.ClearAll(false); err != nil {
		PrintError(fmt.Sprint("ClearAll:", err))
		return
	}
	PrintSuccess(fmt.Sprint("ClearAll: OK"))
}

func handleListSSTables(e *core.Engine, p []string) {
	tables := e.ListSSTables()
	if len(tables) == 0 {
		PrintSuccess("No SSTables loaded.")
		return
	}
	for _, t := range tables {
		PrintSuccess(fmt.Sprintf("  id=%-4d  layer=%d  %s", t.Id, t.Layer, filepath.Base(t.Path)))
	}
}

func handleValidateSSTable(e *core.Engine, p []string) {
	if len(p) != 2 {
		PrintError("Usage: validate-sstable <id>")
		return
	}
	var id int
	if _, err := fmt.Sscan(p[1], &id); err != nil {
		PrintError("Invalid id")
		return
	}
	path, result, err := e.ValidateSSTable(id)
	if err != nil {
		PrintError(fmt.Sprintf("validate-sstable: %v", err))
		return
	}
	fmt.Printf("SSTable: %s\n", filepath.Base(path))
	if result.Valid {
		PrintSuccess("✓ Merkle tree valid — all blocks intact")
	} else {
		PrintError(fmt.Sprintf("✗ Merkle tree INVALID — %d corrupted block(s)", len(result.CorruptedBlocks)))
		PrintError(fmt.Sprintf("  Expected root: %x", result.ExpectedRootHash))
		PrintError(fmt.Sprintf("  Actual root:   %x", result.ActualRootHash))
		for _, b := range result.CorruptedBlocks {
			PrintError(fmt.Sprintf("  Corrupted block index: %d", b))
		}
	}
}
