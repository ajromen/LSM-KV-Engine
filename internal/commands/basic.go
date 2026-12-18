package commands

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ajromen/LSM-KV-Engine/internal/core"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

func init() {
	register(Command{Name: "put", Run: put, Web: true})
	register(Command{Name: "get", Run: get, Web: true})
	register(Command{Name: "del", Run: del, Web: true})
	register(Command{Name: "del-range", Run: delRange, Web: true})
	register(Command{Name: "list-sstables", Run: listSSTables, Web: true})
	register(Command{Name: "validate-sstable", Run: validateSSTable, Web: true})
}

func put(e *core.Engine, p []string) Result {
	if len(p) < 3 || len(p) > 4 {
		return Fail("Usage: put <key> <value> [ttl]")
	}
	var err error
	if len(p) == 4 {
		ttl, perr := ParseTTL(p[3])
		if perr != nil {
			return Fail("TTL must be a number")
		}
		err = e.PutWithTTL([]byte(p[1]), []byte(p[2]), ttl)
	} else {
		err = e.Put([]byte(p[1]), []byte(p[2]))
	}
	if err != nil {
		return FailErr("Put: ", err)
	}
	return OK("Put: %s OK", p[1])
}

func get(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: get <key>")
	}
	v, found, err := e.Get([]byte(p[1]))
	if err != nil {
		return FailErr("Get: ", err)
	}
	if !found {
		return Result{Text: "Get: key '" + p[1] + "' not found", Kind: KindError, Err: apperr.ErrNotFound}
	}
	return OK("%s", v)
}

func del(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: del <key>")
	}
	if err := e.Delete([]byte(p[1])); err != nil {
		return FailErr("Delete: ", err)
	}
	return OK("Delete: %s OK", p[1])
}

func delRange(e *core.Engine, p []string) Result {
	if len(p) != 3 {
		return Fail("Usage: del-range <key1> <key2>")
	}
	startKey := p[1]
	endKey := p[2]
	if err := e.RangeDelete([]byte(startKey), []byte(endKey)); err != nil {
		return FailErr("RangeDel: ", err)
	}
	return OK("RangeDel: %s %s OK", startKey, endKey)
}

func listSSTables(e *core.Engine, p []string) Result {
	tables := e.ListSSTables()
	if len(tables) == 0 {
		return OK("No SSTables loaded.")
	}
	lines := make([]string, len(tables))
	for i, t := range tables {
		lines[i] = fmt.Sprintf("  id=%-4d  layer=%d  %s", t.Id, t.Layer, filepath.Base(t.Path))
	}
	return OK("%s", strings.Join(lines, "\n"))
}

func validateSSTable(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: validate-sstable <id>")
	}
	var id int
	if _, err := fmt.Sscan(p[1], &id); err != nil {
		return Fail("Invalid id")
	}
	path, result, err := e.ValidateSSTable(id)
	if err != nil {
		return FailErr("validate-sstable: ", err)
	}
	header := fmt.Sprintf("SSTable: %s\n", filepath.Base(path))
	if result.Valid {
		return OK("%s✓ Merkle tree valid — all blocks intact", header)
	}
	var b strings.Builder
	b.WriteString(header)
	fmt.Fprintf(&b, "✗ Merkle tree INVALID — %d corrupted block(s)\n", len(result.CorruptedBlocks))
	fmt.Fprintf(&b, "  Expected root: %x\n", result.ExpectedRootHash)
	fmt.Fprintf(&b, "  Actual root:   %x", result.ActualRootHash)
	for _, blk := range result.CorruptedBlocks {
		fmt.Fprintf(&b, "\n  Corrupted block index: %d", blk)
	}
	return Fail("%s", b.String())
}
