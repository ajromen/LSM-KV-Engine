package core

import (
	"bytes"

	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/enums"
	"github.com/ajromen/LSM-KV-Engine/internal/merge"
	"github.com/ajromen/LSM-KV-Engine/internal/probabilistics"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

// ---- BloomFilter ----

func (engine *Engine) BFCreate(name string, expectedElements uint, falsePositiveRate float64) error {
	key := merge.ProbKey(merge.TypeBloom, name)

	exists, err := engine.probExists(key)
	if err != nil {
		return err
	}
	if exists {
		return apperr.New(apperr.CodeAlreadyExists, "engine.BFCreate", "BloomFilter '%s' already exists", name)
	}

	bf := probabilistics.NewBloomFilterWithParams(expectedElements, falsePositiveRate, nil)
	data, err := bf.ToBytes()
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.BFCreate", err)
	}

	engine.lsm.SnapshotProbKey(key)
	return engine.probPut(key, merge.WrapBaseState(data), enums.OpTypeMerge)
}

func (engine *Engine) BFAdd(name string, element []byte) error {
	key := merge.ProbKey(merge.TypeBloom, name)

	if err := engine.ensureProbExists(key, "BloomFilter", name); err != nil {
		return err
	}

	operand := merge.WrapOperand(merge.OpAdd, element)
	return engine.probPut(key, operand, enums.OpTypeMerge)
}

func (engine *Engine) BFContains(name string, element []byte) (bool, error) {
	key := merge.ProbKey(merge.TypeBloom, name)

	state, found, err := engine.probGet(key)
	if err != nil {
		return false, err
	}
	if !found {
		return false, apperr.New(apperr.CodeNotFound, "engine.BFContains", "BloomFilter '%s' does not exist", name)
	}

	bf := &probabilistics.BloomFilter{}
	if err := bf.FromBytes(state); err != nil {
		return false, apperr.Wrap(apperr.CodeCorruption, "engine.BFContains", err)
	}

	return bf.MightContain(element), nil
}

func (engine *Engine) BFDelete(name string) error {
	return engine.probDelete(merge.ProbKey(merge.TypeBloom, name))
}

// ---- CountMinSketch ----

func (engine *Engine) CMSCreate(name string) error {
	key := merge.ProbKey(merge.TypeCMS, name)

	exists, err := engine.probExists(key)
	if err != nil {
		return err
	}
	if exists {
		return apperr.New(apperr.CodeAlreadyExists, "engine.CMSCreate", "CountMinSketch '%s' already exists", name)
	}

	cfg := config.GetSettings().ProbabilisticType.CountMinSketch
	cms := probabilistics.NewCountMinSketch(cfg)

	var buf bytes.Buffer
	if _, err := cms.WriteTo(&buf); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.CMSCreate", err)
	}

	engine.lsm.SnapshotProbKey(key)
	return engine.probPut(key, merge.WrapBaseState(buf.Bytes()), enums.OpTypeMerge)
}

func (engine *Engine) CMSAdd(name string, event []byte) error {
	key := merge.ProbKey(merge.TypeCMS, name)

	if err := engine.ensureProbExists(key, "CountMinSketch", name); err != nil {
		return err
	}

	operand := merge.WrapOperand(merge.OpAdd, event)
	return engine.probPut(key, operand, enums.OpTypeMerge)
}

func (engine *Engine) CMSFrequency(name string, event []byte) (uint, error) {
	key := merge.ProbKey(merge.TypeCMS, name)

	state, found, err := engine.probGet(key)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, apperr.New(apperr.CodeNotFound, "engine.CMSFrequency", "CountMinSketch '%s' does not exist", name)
	}

	cms := &probabilistics.CountMinSketch{}
	if _, err := cms.ReadFrom(bytes.NewReader(state)); err != nil {
		return 0, apperr.Wrap(apperr.CodeCorruption, "engine.CMSFrequency", err)
	}

	return cms.Estimate(event), nil
}

func (engine *Engine) CMSDelete(name string) error {
	return engine.probDelete(merge.ProbKey(merge.TypeCMS, name))
}

// ---- HyperLogLog ----

func (engine *Engine) HLLCreate(name string) error {
	key := merge.ProbKey(merge.TypeHLL, name)

	exists, err := engine.probExists(key)
	if err != nil {
		return err
	}
	if exists {
		return apperr.New(apperr.CodeAlreadyExists, "engine.HLLCreate", "HyperLogLog '%s' already exists", name)
	}

	hll := probabilistics.NewHyperLogLog()
	data, err := hll.ToBytes()
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.HLLCreate", err)
	}

	engine.lsm.SnapshotProbKey(key)
	return engine.probPut(key, merge.WrapBaseState(data), enums.OpTypeMerge)
}

func (engine *Engine) HLLAdd(name string, element []byte) error {
	key := merge.ProbKey(merge.TypeHLL, name)

	if err := engine.ensureProbExists(key, "HyperLogLog", name); err != nil {
		return err
	}

	operand := merge.WrapOperand(merge.OpAdd, element)
	return engine.probPut(key, operand, enums.OpTypeMerge)
}

func (engine *Engine) HLLCardinality(name string) (uint64, error) {
	key := merge.ProbKey(merge.TypeHLL, name)

	state, found, err := engine.probGet(key)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, apperr.New(apperr.CodeNotFound, "engine.HLLCardinality", "HyperLogLog '%s' does not exist", name)
	}

	hll := &probabilistics.HyperLogLog{}
	if err := hll.FromBytes(state); err != nil {
		return 0, apperr.Wrap(apperr.CodeCorruption, "engine.HLLCardinality", err)
	}

	return hll.Count(), nil
}

func (engine *Engine) HLLDelete(name string) error {
	return engine.probDelete(merge.ProbKey(merge.TypeHLL, name))
}

// ---- SimHash ----
// SimHash does NOT use merge operators, each call stores/replaces the fingerprint.

func (engine *Engine) SimHashStore(name string, text string) error {
	key := merge.ProbKey(merge.TypeSimHash, name)
	sh := probabilistics.NewSimHashWithSeed(defaultSimHashSeed)
	sh.HashText(text)
	data, err := sh.ToBytes()
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.SimHashStore", err)
	}
	// SimHash uses normal Upsert, only latest fingerprint is relevant
	return engine.probPut(key, merge.WrapBaseState(data), enums.OpTypePut)
}

func (engine *Engine) SimHashDistance(name1, name2 string) (uint8, error) {
	get := func(name string) (*probabilistics.SimHash, error) {
		key := merge.ProbKey(merge.TypeSimHash, name)
		v, found, err := engine.lsm.Get(key)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "engine.SimHashDistance", err)
		}
		if !found {
			return nil, apperr.New(apperr.CodeNotFound, "engine.SimHashDistance", "SimHash '%s' not found", name)
		}
		if len(v) == 0 || v[0] != merge.BaseStateMarker {
			return nil, apperr.New(apperr.CodeCorruption, "engine.SimHashDistance", "invalid SimHash state for '%s'", name)
		}
		sh := &probabilistics.SimHash{}
		if err := sh.FromBytes(v[1:]); err != nil {
			return nil, apperr.Wrap(apperr.CodeCorruption, "engine.SimHashDistance", err)
		}
		return sh, nil
	}
	sh1, err := get(name1)
	if err != nil {
		return 0, err
	}
	sh2, err := get(name2)
	if err != nil {
		return 0, err
	}
	dist, err := sh1.DistanceTo(sh2)
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeInternal, "engine.SimHashDistance", err)
	}
	return dist, nil
}

func (engine *Engine) SimHashDelete(name string) error {
	return engine.probDelete(merge.ProbKey(merge.TypeSimHash, name))
}

// ---- internal helpers ----

func (engine *Engine) probPut(key []byte, value []byte, opType enums.OpType) error {
	seqId := engine.seqGen.Next()
	if err := engine.wal.Put(key, value, seqId, opType); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.probPut", err)
	}
	if err := engine.lsm.Put(key, value, seqId, opType); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.probPut", err)
	}
	return nil
}

func (engine *Engine) probDelete(key []byte) error {
	seqId := engine.seqGen.Next()
	if err := engine.wal.Put(key, nil, seqId, enums.OpTypeDel); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.probDelete", err)
	}
	if err := engine.lsm.Put(key, nil, seqId, enums.OpTypeDel); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.probDelete", err)
	}
	return nil
}

func (engine *Engine) probGet(key []byte) ([]byte, bool, error) {
	// First check the current visible state of the key.
	// This makes tombstones work correctly:
	// create -> add -> delete -> read should return not found.
	_, found, err := engine.lsm.Get(key)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}

	return engine.lsm.GetMerged(key)
}

func (engine *Engine) probExists(key []byte) (bool, error) {
	_, found, err := engine.probGet(key)
	if err != nil {
		return false, err
	}
	return found, nil
}

func (engine *Engine) ensureProbExists(key []byte, typeName string, name string) error {
	exists, err := engine.probExists(key)
	if err != nil {
		return err
	}
	if !exists {
		return apperr.New(apperr.CodeNotFound, "engine.ensureProbExists", "%s '%s' does not exist", typeName, name)
	}
	return nil
}
