package lsm

import (
	"fmt"
	"time"

	"github.com/ajromen/LSM-KV-Engine/internal/cache"
	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/enums"
	"github.com/ajromen/LSM-KV-Engine/internal/iterator"
	"github.com/ajromen/LSM-KV-Engine/internal/memtable"
	mergeop "github.com/ajromen/LSM-KV-Engine/internal/merge"
	"github.com/ajromen/LSM-KV-Engine/internal/sstable"
	"github.com/ajromen/LSM-KV-Engine/internal/ttl"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

type LSM struct {
	memtableeManager    *memtable.MemtableManager
	sstableManager      *sstable.SSTableManager
	strategy            CompactionStrategy
	readCache           *cache.LRU[string, *sstable.Record]
	EngineFlushCallback func(maxSeqId uint64) error
}

func NewLSM(dataDir string, engineFlushCallback func(maxSeqId uint64) error) (*LSM, error) {
	lsm := LSM{}
	sstableManager, err := sstable.NewSSTableManager(dataDir)
	if err != nil {
		return nil, err
	}
	lsm.sstableManager = sstableManager
	stt := config.GetSettings()
	switch stt.LSMTree.CompactionAlgorithm {
	case enums.LeveledCompaction:
		lsm.strategy = LeveledCompaction{
			L1MaxBytes:          int64(stt.Memtable.MemtableMaxSizeBytes) * int64(stt.LSMTree.LevelSizeMultiplier),
			LevelSizeMultiplier: stt.LSMTree.LevelSizeMultiplier,
			MaxHeight:           stt.LSMTree.MaxHeight,
		}
	case enums.SizeTieredCompaction:
		lsm.strategy = SizeTiredCompaction{
			MinMergeThreshold: stt.LSMTree.MinMergeThreshold,
			MaxHeight:         stt.LSMTree.MaxHeight,
		}
	}

	lsm.EngineFlushCallback = engineFlushCallback

	factory := memtable.NewFactory(stt.Memtable)
	memManager := memtable.NewMemtableManager(3, 0, factory, lsm.onFlush)
	lsm.memtableeManager = memManager
	lsm.readCache = cache.NewLRU[string, *sstable.Record](stt.LSMTree.ReadCacheSize)
	return &lsm, nil
}

func (l *LSM) onFlush(entries []memtable.MemtableEntry, rangeDelEntries []memtable.MemtableEntry) error {
	var maxSeqId uint64
	for _, e := range entries {
		if e.SeqId > maxSeqId {
			maxSeqId = e.SeqId
		}
	}
	for _, e := range rangeDelEntries {
		if e.SeqId > maxSeqId {
			maxSeqId = e.SeqId
		}
	}

	if err := l.sstableManager.FlushToSSTable(entries, rangeDelEntries); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "lsm.flush", err)
	}

	if l.EngineFlushCallback != nil {
		if err := l.EngineFlushCallback(maxSeqId); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "lsm.flushCallback", err)
		}
	}

	// TODO set this in a goroutine
	if err := l.strategy.Compact(l.sstableManager); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "lsm.compact", err)
	}
	return nil
}

func (l *LSM) Put(key []byte, value []byte, seqId uint64, opType enums.OpType) error {
	// copy array
	value = append([]byte(nil), value...)
	key = append([]byte(nil), key...)
	if err := l.memtableeManager.Put(key, value, seqId, opType); err != nil {
		return err
	}
	switch opType {
	case enums.OpTypeDel, enums.OpTypeRangeDel:
		l.readCache.Put(string(key), nil)
	case enums.OpTypeMerge:
		l.readCache.Delete(string(key))
	default:
		l.readCache.Put(string(key), &sstable.Record{Value: value, ExpiresAt: 0})
	}
	return nil
}

func (l *LSM) PutWithTTL(key []byte, value []byte, seqId uint64, opType enums.OpType, ttl int64) error {
	value = append([]byte(nil), value...)
	key = append([]byte(nil), key...)
	if err := l.memtableeManager.PutWithTTL(key, value, seqId, opType, ttl); err != nil {
		return err
	}
	l.readCache.Put(string(key), &sstable.Record{
		Value:     value,
		ExpiresAt: time.Now().UnixMilli() + ttl,
	})
	return nil
}

// Err returns the first error reported by the asynchronous flush path.
func (l *LSM) Err() error { return l.memtableeManager.Err() }

// Remove physically deletes a specific version of a key from the active memtable.
// Used exclusively for batch rollback.
func (l *LSM) Remove(key []byte, seqId uint64) {
	l.memtableeManager.Remove(key, seqId)
	l.readCache.Put(string(key), nil)
}

func (l *LSM) Get(key []byte) ([]byte, bool, error) {
	// 1. check memtable
	entry, found := l.memtableeManager.Get(key)
	if found {
		if entry == nil {
			l.readCache.Put(string(key), nil)
			return nil, false, nil
		}
		rec := &sstable.Record{Value: entry.Value, ExpiresAt: entry.ExpiresAt}
		l.readCache.Put(string(key), rec)
		return entry.Value, true, nil
	}

	if config.GetSettings().Debug {
		fmt.Printf("Key not found in memtable checking cache\n")
	}

	// 2. check cache

	if rec, ok := l.readCache.Get(string(key)); ok {
		if rec == nil {
			return nil, false, nil
		}
		if rec.ExpiresAt > 0 && rec.ExpiresAt <= time.Now().UnixMilli() {
			l.readCache.Put(string(key), nil)
			return nil, false, nil
		}
		return rec.Value, true, nil
	}

	if config.GetSettings().Debug {
		fmt.Printf("Key not found in cache checking sstable\n")
	}

	// 3. check SSTable
	record, found, err := l.sstableManager.Get(key)
	if err != nil {
		return nil, false, err
	}
	if found {
		if l.memtableeManager.IsCoveredByRangeDel(key, record.SeqId) {
			return nil, false, nil
		}
		if record.ExpiresAt > 0 && record.ExpiresAt < time.Now().UnixMilli() {
			l.readCache.Put(string(key), nil)
			return nil, false, nil
		}
		if record.OpType != enums.OpTypeMerge {
			l.readCache.Put(string(key), record)
		}
		return record.Value, true, nil
	}

	return nil, false, nil
}

func (l *LSM) GetTTL(key []byte) (int64, bool, error) {
	entry, found := l.memtableeManager.Get(key)
	if found {
		if entry == nil {
			return 0, false, nil
		}
		return entry.ExpiresAt, true, nil
	}

	// check cache
	if rec, ok := l.readCache.Get(string(key)); ok {
		if rec == nil {
			return 0, false, nil
		}
		if rec.ExpiresAt > 0 && rec.ExpiresAt < time.Now().UnixMilli() {
			l.readCache.Put(string(key), nil)
			return 0, false, nil
		}
		return rec.ExpiresAt, true, nil
	}

	record, found, err := l.sstableManager.Get(key)
	if err != nil {
		return 0, false, err
	}
	if found {
		if record.ExpiresAt > 0 && record.ExpiresAt < time.Now().UnixMilli() {
			return 0, false, nil
		}
		return record.ExpiresAt, true, nil
	}
	return 0, false, nil
}

// PutMerge writes a merge record (either base state or operand) for a probabilistic key.
func (l *LSM) PutMerge(key []byte, value []byte, seqId uint64) error {
	// Always use Insert (not Upsert) — versioning is needed for merge
	// Route through Put with OpTypeMerge so the manager uses Insert
	return l.memtableeManager.Put(key, value, seqId, enums.OpTypeMerge)
}

// PutProbBase writes the initial base state of a probabilistic structure.
func (l *LSM) PutProbBase(key []byte, value []byte, seqId uint64) error {
	return l.memtableeManager.Put(key, value, seqId, enums.OpTypePut)
}

// GetMerged reconstructs a probabilistic structure by applying all merge operands.
func (l *LSM) GetMerged(key []byte) ([]byte, bool, error) {
	versions, err := l.GetVersions(key, 0)
	if err != nil {
		return nil, false, err
	}
	if len(versions) == 0 {
		return nil, false, nil
	}
	state, err := mergeop.ApplyAll(key, versions)
	if err != nil {
		return nil, false, err
	}
	if state == nil {
		return nil, false, nil
	}
	return state, true, nil
}

func (l *LSM) SnapshotProbKey(key []byte) {
	l.memtableeManager.Snapshot(key)
	l.sstableManager.AddSnapshotKey(key)
}

// flushes memtable
func (l *LSM) Finish() error {
	return l.memtableeManager.Close()
}

func (l *LSM) ClearAll() error {
	l.readCache.Clear()
	l.memtableeManager.ResetAll()
	return l.sstableManager.ClearAll()
}

func (l *LSM) GetMaxSeqId() uint64 {
	return l.sstableManager.Manifest.MaxSeqId
}

// NewDBIterator creates a DBIterator that merges memtable and sstable data
// start/end are used to filter which SSTables to include
func (l *LSM) NewDBIterator(start, end []byte) (*iterator.DBIterator, error) {
	memIt := l.memtableeManager.EntryIterator()
	sstIt, err := l.sstableManager.EntryIterator(start, end)
	if err != nil {
		return nil, err
	}
	return iterator.NewDBIteratorWithRangeDel(memIt, sstIt, l.memtableeManager.IsCoveredByRangeDel), nil
}

// NewRangeIterator creates a RangeIterator over [lower, upper]
func (l *LSM) NewRangeIterator(lower, upper []byte) (*iterator.RangeIterator, error) {
	dbIt, err := l.NewDBIterator(lower, upper)
	if err != nil {
		return nil, err
	}
	return iterator.NewRangeIterator(dbIt, lower, upper), nil
}

// NewPrefixIterator creates a PrefixIterator for the given prefix
func (l *LSM) NewPrefixIterator(prefix []byte) (*iterator.PrefixIterator, error) {
	upper := append(append([]byte(nil), prefix...), 0xFF)
	dbIt, err := l.NewDBIterator(prefix, upper)
	if err != nil {
		return nil, err
	}
	return iterator.NewPrefixIterator(dbIt, prefix), nil
}

func (l *LSM) GetAllTTLFomSST() (*ttl.ExpiryHeap, error) {
	return l.sstableManager.GetAllTTL()
}

func (l *LSM) Snapshot(key []byte) {
	l.memtableeManager.Snapshot(key)
	l.sstableManager.AddSnapshotKey(key)
}

// GetVersions returns all versions of key, newest first
func (l *LSM) GetVersions(key []byte, maxVersions int) ([][]byte, error) {
	seen := make(map[uint64]struct{})
	var values [][]byte
	for _, e := range l.memtableeManager.GetVersions(key, maxVersions) {
		if _, dup := seen[e.SeqId]; !dup {
			seen[e.SeqId] = struct{}{}
			values = append(values, e.Value)
		}
		if maxVersions > 0 && len(values) >= maxVersions {
			return values, nil
		}
	}

	remaining := 0
	if maxVersions > 0 {
		remaining = maxVersions - len(values)
		if remaining <= 0 {
			return values, nil
		}
	}

	sstVersions, err := l.sstableManager.GetVersions(key, remaining)
	if err != nil {
		return nil, err
	}
	for _, r := range sstVersions {
		if _, dup := seen[r.SeqId]; !dup {
			seen[r.SeqId] = struct{}{}
			values = append(values, r.Value)
		}
		if maxVersions > 0 && len(values) >= maxVersions {
			break
		}
	}
	return values, nil
}

func (l *LSM) GetManifest() sstable.Manifest {
	return *l.sstableManager.Manifest
}

func (l *LSM) ValidateSSTable(id int) (string, *sstable.ValidationResult, error) {
	return l.sstableManager.ValidateSSTable(id)
}

func (l *LSM) ListSSTables() []sstable.SSTableInfo {
	return l.sstableManager.ListSSTables()
}
