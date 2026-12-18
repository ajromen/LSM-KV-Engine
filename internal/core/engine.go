package core

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ajromen/LSM-KV-Engine/internal/backup"
	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/enums"
	"github.com/ajromen/LSM-KV-Engine/internal/lsm"
	"github.com/ajromen/LSM-KV-Engine/internal/merge"
	"github.com/ajromen/LSM-KV-Engine/internal/notifier"
	"github.com/ajromen/LSM-KV-Engine/internal/sequence"
	"github.com/ajromen/LSM-KV-Engine/internal/shared"
	"github.com/ajromen/LSM-KV-Engine/internal/sstable"
	"github.com/ajromen/LSM-KV-Engine/internal/token_bucket"
	"github.com/ajromen/LSM-KV-Engine/internal/ttl"
	"github.com/ajromen/LSM-KV-Engine/internal/wal"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

var defaultSimHashSeed = []byte("lsm-kv-engine-simhash-seed-v1")

func NewEngine() (*Engine, error) {
	dataDir := config.GetSettings().SavePath
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "engine.NewEngine", err)
	}

	backupManager, err := backup.NewBackupManager()
	if err != nil {
		return nil, err
	}

	engine := &Engine{
		inMemoryTTL:   config.GetSettings().TTL.InMemoryTTL,
		notifier:      notifier.NewNotifier(),
		backupManager: backupManager,
	}

	if err := engine.initializeComponents(); err != nil {
		return nil, err
	}

	return engine, nil
}

func (engine *Engine) initializeComponents() error {
	dataDir := config.GetSettings().SavePath

	newLsm, err := lsm.NewLSM(dataDir, engine.MemtableFlushed)
	if err != nil {
		return err
	}
	engine.lsm = newLsm

	engine.wal, err = wal.OpenWAL()
	if err != nil {
		return err
	}

	err = engine.recover()
	if err != nil {
		return err
	}

	cfg := config.GetSettings().TokenBucket
	if cfg.MaxTokens > 0 {
		engine.tokenBucket = nil
		existing, found, err := engine.lsm.Get([]byte(token_bucket.InternalKey))
		if err == nil && found {
			tb := token_bucket.Deserialize(existing)
			if tb != nil {
				engine.tokenBucket = tb
			}
		}
		if engine.tokenBucket == nil {
			engine.tokenBucket = token_bucket.New(cfg.MaxTokens, cfg.ResetIntervalMs)
			if err := engine.persistTokenBucket(); err != nil {
				return err
			}
		}
	}

	if engine.inMemoryTTL {
		engine.ttlJanitor = ttl.NewTTLJanitor(engine.notifier)
		heap, err := engine.lsm.GetAllTTLFomSST()
		if err != nil {
			return err
		}
		engine.ttlJanitor.Init(heap)
		go engine.ttlJanitor.Run()
	}

	return nil
}

func (engine *Engine) reinitialize() error {
	if engine.inMemoryTTL {
		engine.ttlJanitor.Stop()
	}
	return engine.initializeComponents()
}

// check manifest
// check wal
func (engine *Engine) recover() error {
	var maxSeq uint64
	maxSeq = engine.lsm.GetMaxSeqId()

	records, err := engine.wal.Recover()
	if err != nil {
		return err
	}

	for _, r := range records {
		var err error
		switch r.OpType {
		case enums.OpTypeDel:
			err = engine.lsm.Put(r.Key, nil, r.SeqId, enums.OpTypeDel)
		case enums.OpTypePut:
			err = engine.lsm.Put(r.Key, r.Value, r.SeqId, enums.OpTypePut)
		case enums.OpTypeMerge:
			err = engine.lsm.Put(r.Key, r.Value, r.SeqId, enums.OpTypeMerge)
		case enums.OpTypeRangeDel:
			err = engine.lsm.Put(r.Key, r.Value, r.SeqId, enums.OpTypeRangeDel)
		default:
			return apperr.New(apperr.CodeCorruption, "engine.recover", "unknown op type: %v", r.OpType)
		}
		if err != nil {
			return apperr.Wrapf(apperr.CodeInternal, "engine.recover", err, "replaying sequence %d", r.SeqId)
		}
		if r.SeqId > maxSeq {
			maxSeq = r.SeqId
		}
	}
	if config.GetSettings().Debug {
		fmt.Printf("Recovered %d records from WAL\n", len(records))
	}

	engine.seqGen = sequence.NewSequenceGenerator(maxSeq)
	return nil
}

func (engine *Engine) Put(key []byte, value []byte) error {
	if merge.IsProbKey(key) {
		return apperr.New(apperr.CodeInvalidArgument, "engine.Put", "key is reserved for probabilistic structures")
	}

	if err := engine.checkRateLimit(); err != nil {
		return err
	}

	if string(key) == token_bucket.InternalKey {
		return apperr.New(apperr.CodeInvalidArgument, "engine.Put", "key is reserved by the engine")
	}

	seqId := engine.seqGen.Next()
	if err := engine.wal.Put(key, value, seqId, enums.OpTypePut); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.Put", err)
	}
	if err := engine.lsm.Put(key, value, seqId, enums.OpTypePut); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.Put", err)
	}
	engine.notifier.NotifyPut(key, value)
	return nil
}

func (engine *Engine) PutWithTTL(key []byte, value []byte, ttl int64) error {
	if merge.IsProbKey(key) {
		return apperr.New(apperr.CodeInvalidArgument, "engine.PutWithTTL", "key is reserved for probabilistic structures")
	}
	seqId := engine.seqGen.Next()
	if err := engine.wal.Put(key, value, seqId, enums.OpTypePut); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.PutWithTTL", err)
	}
	if engine.inMemoryTTL {
		engine.ttlJanitor.AddTTL(shared.TTLEntry{ExpiresAt: time.Now().UnixMilli() + ttl, Key: key})
	}
	if err := engine.lsm.PutWithTTL(key, value, seqId, enums.OpTypePut, ttl); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.PutWithTTL", err)
	}
	engine.notifier.NotifyPut(key, value)
	return nil
}

func (engine *Engine) Get(key []byte) ([]byte, bool, error) {
	if merge.IsProbKey(key) {
		return nil, false, nil
	}

	if err := engine.checkRateLimit(); err != nil {
		return nil, false, err
	}

	if string(key) == token_bucket.InternalKey {
		return nil, false, apperr.New(apperr.CodeNotFound, "engine.Get", "key not found")
	}

	value, found, err := engine.lsm.Get(key)
	return value, found, err
}

func (engine *Engine) GetTTL(key []byte) (int64, bool, error) {
	value, found, err := engine.lsm.GetTTL(key)
	return value, found, err
}

func (engine *Engine) Delete(key []byte) error {
	if merge.IsProbKey(key) {
		return apperr.New(apperr.CodeInvalidArgument, "engine.Delete", "key is reserved for probabilistic structures")
	}
	if err := engine.checkRateLimit(); err != nil {
		return err
	}
	if string(key) == token_bucket.InternalKey {
		return apperr.New(apperr.CodeInvalidArgument, "engine.Delete", "key is reserved by the engine")
	}

	if config.GetSettings().Debug {
		fmt.Printf("\nDeleting key %s\n", string(key))
	}
	seqId := engine.seqGen.Next()
	if err := engine.wal.Put(key, nil, seqId, enums.OpTypeDel); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.Delete", err)
	}
	if err := engine.lsm.Put(key, nil, seqId, enums.OpTypeDel); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.Delete", err)
	}
	engine.notifier.NotifyDelete(key)
	return nil
}

func (engine *Engine) RangeDelete(startKey []byte, endKey []byte) error {
	if merge.IsProbKey(startKey) || merge.IsProbKey(endKey) {
		return apperr.New(apperr.CodeInvalidArgument, "engine.RangeDelete", "key is reserved for probabilistic structures")
	}
	seqId := engine.seqGen.Next()
	if err := engine.wal.Put(startKey, endKey, seqId, enums.OpTypeRangeDel); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.RangeDelete", err)
	}
	if err := engine.lsm.Put(startKey, endKey, seqId, enums.OpTypeRangeDel); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.RangeDelete", err)
	}
	engine.notifier.NotifyDeleteRange(startKey, endKey)
	return nil
}

func (engine *Engine) Close() error {
	if engine.inMemoryTTL {
		engine.ttlJanitor.Stop()
	}
	//wal finish write
	if err := engine.lsm.Finish(); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.Close", err)
	}
	return nil
}

func (engine *Engine) MemtableFlushed(maxFlushedSeqId uint64) error {
	if err := engine.wal.MemtableFlushed(maxFlushedSeqId); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.MemtableFlushed", err)
	}
	return nil
}

func (engine *Engine) ClearAll(forBackup bool) error {
	if err := engine.lsm.ClearAll(); err != nil {
		return apperr.Wrapf(apperr.CodeInternal, "engine.ClearAll", err, "lsm clear failed")
	}

	if err := engine.wal.ClearAll(!forBackup); err != nil {
		return apperr.Wrapf(apperr.CodeInternal, "engine.ClearAll", err, "wal clear failed")
	}

	if err := clearDataDir(config.GetSettings().SavePath); err != nil {
		return err
	}

	if engine.inMemoryTTL {
		engine.ttlJanitor.ClearAll()
	}

	return nil
}

func clearDataDir(dataDir string) error {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.clearDataDir", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(dataDir, entry.Name())); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "engine.clearDataDir", err)
		}
	}
	return nil
}

func (engine *Engine) Subscribe(lower, upper string, bufferSize int) *notifier.Listener {
	return engine.notifier.Subscribe([]byte(lower), []byte(upper), bufferSize)
}

func (engine *Engine) Unsubscribe(l *notifier.Listener) {
	engine.notifier.Unsubscribe(l)
}

func (engine *Engine) ValidateSSTable(id int) (string, *sstable.ValidationResult, error) {
	return engine.lsm.ValidateSSTable(id)
}

func (engine *Engine) ListSSTables() []sstable.SSTableInfo {
	return engine.lsm.ListSSTables()
}
