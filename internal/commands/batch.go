package commands

import "github.com/ajromen/LSM-KV-Engine/internal/core"

func init() {
	register(Command{Name: "batch-write", Run: batchWrite, Web: true})
	register(Command{Name: "batch-delete", Run: batchDelete, Web: true})
}

func batchWrite(e *core.Engine, p []string) Result {
	if len(p) < 3 || len(p)%2 == 0 {
		return Fail("Usage: batch-write <key1> <val1> [<key2> <val2> ...]")
	}
	pairs := make([]core.KeyValue, 0, (len(p)-1)/2)
	for i := 1; i < len(p); i += 2 {
		pairs = append(pairs, core.KeyValue{
			Key:   []byte(p[i]),
			Value: []byte(p[i+1]),
		})
	}
	if err := e.BatchWrite(pairs); err != nil {
		return FailErr("BatchWrite failed (rolled back): ", err)
	}
	return OK("BatchWrite: %d pairs written OK", len(pairs))
}

func batchDelete(e *core.Engine, p []string) Result {
	if len(p) < 2 {
		return Fail("Usage: batch-delete <key1> [<key2> ...]")
	}
	keys := make([][]byte, 0, len(p)-1)
	for _, k := range p[1:] {
		keys = append(keys, []byte(k))
	}
	if err := e.BatchDelete(keys); err != nil {
		return FailErr("BatchDelete failed: ", err)
	}
	return OK("BatchDelete: %d keys deleted OK", len(keys))
}
