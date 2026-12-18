package sstable

import (
	"bytes"
	"os"

	"github.com/ajromen/LSM-KV-Engine/internal/block"
	"github.com/ajromen/LSM-KV-Engine/internal/encoders"
	"github.com/ajromen/LSM-KV-Engine/internal/enums"
	"github.com/ajromen/LSM-KV-Engine/internal/iterator"
	"github.com/ajromen/LSM-KV-Engine/internal/structures"
)

// sstableBlockSource provides block-level acces to an SSTable
// it is responsible for loading data blocks, caching already-read blocks in memory and creating iterators over individual blocks
// this abstraction prevents sstable iterators from needing to know anything about block managing
type sstableBlockSource struct {
	reader     *SSTableReader
	numBlocks  int
	blockSize  int
	blockCache map[int][]byte
}

// newSSTableBlockSource constructs a block source from an SSTableReader
func newSSTableBlockSource(reader *SSTableReader) *sstableBlockSource {
	numdb, _ := reader.Metadata.GetUint64(FieldNumDataBlocks)
	return &sstableBlockSource{
		reader:     reader,
		numBlocks:  int(numdb),
		blockSize:  reader.blockManager.BlockSize(),
		blockCache: make(map[int][]byte),
	}
}

// loadBlock loads a block from disk if it is not already cached
func (s *sstableBlockSource) loadBlock(n int) ([]byte, error) {
	if data, ok := s.blockCache[n]; ok {
		return data, nil
	}
	dataFilePath := s.reader.filePath
	if _, err := os.Stat(s.reader.filePath + string(DataSegmentExtension)); err == nil {
		dataFilePath = s.reader.filePath + string(DataSegmentExtension)
	}
	key := block.BlockKey{
		FilePath: dataFilePath,
		Offset:   uint32(n),
	}
	data, err := s.reader.blockManager.ReadNoCache(key)
	if err != nil {
		return nil, err
	}
	s.blockCache[n] = data
	return data, nil
}

// blockIteratorRaw creates a raw iterator for n-th block in given sstable
func (s *sstableBlockSource) blockIteratorRaw(n int) (*DataBlockIteratorRaw, error) {
	data, err := s.loadBlock(n)
	if err != nil {
		return nil, err
	}
	ri, _ := s.reader.Metadata.GetUint64(FieldRestartInterval)
	return NewDataBlockIteratorRaw(data, int(ri), encoders.PrefixCompression, s.reader.valueDecoder)
}

// SSTableIteratorRaw iterates over all records in an SSTable at raw level
// exposing all records including tombstones and older versions of same key
type SSTableIteratorRaw struct {
	iterator.Unsupported
	src       *sstableBlockSource
	blockIdx  int
	blockIter *DataBlockIteratorRaw
	current   *Record
	valid     bool
}

// NewSSTableIteratorRaw creates a new raw iterator and positions it at the first record
func NewSSTableIteratorRaw(reader *SSTableReader) (*SSTableIteratorRaw, error) {
	it := &SSTableIteratorRaw{src: newSSTableBlockSource(reader)}
	it.SeekToFirst()
	return it, nil
}

func (it *SSTableIteratorRaw) Valid() bool { return it.valid }

func (it *SSTableIteratorRaw) SeekToFirst() {
	it.blockIdx = 0
	it.blockIter = nil
	it.valid = false
	it.advanceBlock()
}

func (it *SSTableIteratorRaw) SeekToLast() {
	for n := it.src.numBlocks - 1; n >= 0; n-- {
		bi, err := it.src.blockIteratorRaw(n)
		if err != nil {
			continue
		}
		bi.SeekToLast()
		if bi.Valid() {
			it.blockIdx = n
			it.blockIter = bi
			rec := bi.Key()
			it.current = &rec
			it.valid = true
			it.reassembleChunks()
			return
		}
	}
	it.valid = false
}

// Seek positions the iterator to the first record >= target
// this uses the sstable indexing structure - Summary -> Index -> Data
func (it *SSTableIteratorRaw) Seek(target Record) {
	if it.src.reader.SummarySegment == nil {
		if err := it.src.reader.loadSummary(); err != nil {
			it.valid = false
			return
		}
	}
	// find index block containing the key from summary
	indexBlockNum := it.src.reader.SummarySegment.FindIndexBlockNumber(target.Key)
	if indexBlockNum < 0 {
		it.valid = false
		return
	}
	// load that index block
	indexBlock, err := it.src.reader.loadIndexBlock(indexBlockNum)
	if err != nil {
		it.valid = false
		return
	}
	// find entry within index block
	entryIdx := indexBlock.FindBlock(target.Key)
	if entryIdx < 0 {
		it.valid = false
		return
	}
	// take the logical offset of data block from entry in index block
	dataBlockIdx := indexBlock.Entries[entryIdx].BlockIndex
	// create raw iterator over that data block
	blockIterator, err := it.src.blockIteratorRaw(int(dataBlockIdx))
	if err != nil {
		it.valid = false
		return
	}
	// position given iterator on targeting record
	blockIterator.Seek(target)
	it.blockIdx = int(dataBlockIdx)
	it.blockIter = blockIterator
	if blockIterator.Valid() {
		rec := blockIterator.Key()
		it.current = &rec
		it.valid = true
		it.reassembleChunks()
	} else {
		it.blockIdx++
		it.advanceBlock()
	}
}

// Next moves iterator forward
func (it *SSTableIteratorRaw) Next() {
	if !it.valid {
		return
	}
	it.blockIter.Next()
	// check if still inside same block
	if it.blockIter.Valid() {
		rec := it.blockIter.Key()
		it.current = &rec
		it.reassembleChunks()
		return
	}
	// if not move to next block
	it.blockIdx++
	for it.blockIdx < it.src.numBlocks {
		bi, err := it.src.blockIteratorRaw(it.blockIdx)
		if err != nil {
			it.blockIdx++
			continue
		}
		bi.SeekToFirst()
		if bi.Valid() {
			it.blockIter = bi
			rec := bi.Key()
			it.current = &rec
			it.valid = true
			it.reassembleChunks()
			return
		}
		it.blockIdx++
	}
	// end of sstable data
	it.current = nil
	it.valid = false
	it.blockIter = nil
}

func (it *SSTableIteratorRaw) Prev() {
	it.Fail("SSTableIteratorRaw.Prev")
}

func (it *SSTableIteratorRaw) Err() error {
	if err := it.Unsupported.Err(); err != nil {
		return err
	}
	if it.blockIter == nil {
		return nil
	}
	return it.blockIter.Err()
}

// advanceBlock moves forward until a block with at least one record is found.
func (it *SSTableIteratorRaw) advanceBlock() {
	for it.blockIdx < it.src.numBlocks {
		bi, err := it.src.blockIteratorRaw(it.blockIdx)
		if err != nil {
			it.blockIdx++
			continue
		}
		bi.SeekToFirst()
		if bi.Valid() {
			it.blockIter = bi
			rec := bi.Key()
			it.current = &rec
			it.valid = true
			it.reassembleChunks()
			return
		}
		it.blockIdx++
	}
	it.current = nil
	it.valid = false
}

// reassembleChunks checks if the current record is a FIRST chunk and if so,
// reads subsequent MIDDLE/LAST chunks across block boundaries to reconstruct
// the full value. After this call, it.current always holds a complete record.
func (it *SSTableIteratorRaw) reassembleChunks() {
	if it.current == nil || it.current.ChunkType != ChunkTypeFirst {
		return
	}
	assembled := *it.current
	assembled.Value = append([]byte(nil), it.current.Value...)
	for {
		it.blockIter.Next()
		if !it.blockIter.Valid() {
			it.blockIdx++
			moved := false
			for it.blockIdx < it.src.numBlocks {
				bi, err := it.src.blockIteratorRaw(it.blockIdx)
				if err != nil {
					it.blockIdx++
					continue
				}
				bi.SeekToFirst()
				if bi.Valid() {
					it.blockIter = bi
					moved = true
					break
				}
				it.blockIdx++
			}
			if !moved {
				it.current = nil
				it.valid = false
				return
			}
		}

		chunk := it.blockIter.Key()
		assembled.Value = append(assembled.Value, chunk.Value...)

		if chunk.ChunkType == ChunkTypeLast {
			break
		}
		if chunk.ChunkType != ChunkTypeMiddle {
			it.current = nil
			it.valid = false
			return
		}
	}

	assembled.ChunkType = ChunkTypeFull
	it.current = &assembled
}

func (it *SSTableIteratorRaw) Key() Record   { return *it.current }
func (it *SSTableIteratorRaw) Value() Record { return *it.current }

// SSTableIterator iterates over all records in sstable with filtering
// filtering -> skipping older versions of the same key and if the newest version of key is tombstone skip that key completely
// it uses raw sstable iterator and its method but has a special method called advance
type SSTableIterator struct {
	iterator.Unsupported
	raw     *SSTableIteratorRaw
	current *Record
	valid   bool
}

func NewSSTableIterator(reader *SSTableReader) (*SSTableIterator, error) {
	raw, err := NewSSTableIteratorRaw(reader)
	if err != nil {
		return nil, err
	}
	it := &SSTableIterator{raw: raw}
	it.SeekToFirst()
	return it, nil
}

func (it *SSTableIterator) Valid() bool {
	return it.valid
}

func (it *SSTableIterator) SeekToFirst() {
	it.raw.SeekToFirst()
	it.advance(nil)
}

func (it *SSTableIterator) SeekToLast() {
	it.raw.SeekToFirst()
	var last *Record
	var prevKey []byte
	for it.raw.Valid() {
		rec := it.raw.Key()
		if rec.OpType != enums.OpTypeDel && !bytes.Equal(rec.Key, prevKey) {
			cp := rec
			last = &cp
			prevKey = append([]byte(nil), rec.Key...)
		}
		it.raw.Next()
	}
	if last == nil {
		it.valid = false
		return
	}
	it.current = last
	it.valid = true
}

func (it *SSTableIterator) Seek(target Record) {
	it.raw.Seek(target)
	it.advance(nil)
}

func (it *SSTableIterator) Next() {
	if !it.valid {
		return
	}
	prevKey := it.current.Key
	it.raw.Next()
	it.advance(prevKey)
}

func (it *SSTableIterator) Prev() {
	it.Fail("SSTableIterator.Prev")
}

func (it *SSTableIterator) Err() error {
	if err := it.Unsupported.Err(); err != nil {
		return err
	}
	if it.raw == nil {
		return nil
	}
	return it.raw.Err()
}

// advance skips tombstones and duplicate keys.
func (it *SSTableIterator) advance(prevKey []byte) {
	for it.raw.Valid() {
		rec := it.raw.Key()
		if prevKey != nil && bytes.Equal(rec.Key, prevKey) {
			it.raw.Next()
			continue
		}
		if rec.OpType == enums.OpTypeDel {
			prevKey = append([]byte(nil), rec.Key...)
			it.raw.Next()
			continue
		}
		cp := rec
		it.current = &cp
		it.valid = true
		return
	}
	it.current = nil
	it.valid = false
}

func (it *SSTableIterator) Key() Record   { return *it.current }
func (it *SSTableIterator) Value() Record { return *it.current }

// SSTableMergeIteratorRaw merges multiple SSTableIteratorRaw instances using a merge structure
// it produces records in sorted order across all SSTables
type SSTableMergeIteratorRaw struct {
	iterator.Unsupported
	structure structures.MergeStructure[Record]
	current   *Record
	valid     bool
}

var _ iterator.Iterator[Record] = (*SSTableMergeIteratorRaw)(nil)

func NewSSTableMergeIteratorRaw(readers []*SSTableReader, mergeStructure byte) (*SSTableMergeIteratorRaw, error) {
	wrapped := make([]iterator.Iterator[Record], 0, len(readers))
	for _, r := range readers {
		it, err := NewSSTableIteratorRaw(r)
		if err != nil {
			return nil, err
		}
		if it.Valid() {
			wrapped = append(wrapped, it)
		}
	}
	if len(wrapped) == 0 {
		return &SSTableMergeIteratorRaw{valid: false}, nil
	}
	structure := structures.NewMergeStructure(mergeStructure, wrapped, recordComparator)
	m := &SSTableMergeIteratorRaw{structure: structure}
	m.syncFromWinner()
	return m, nil
}

func (m *SSTableMergeIteratorRaw) Valid() bool   { return m.valid }
func (m *SSTableMergeIteratorRaw) Key() Record   { return *m.current }
func (m *SSTableMergeIteratorRaw) Value() Record { return *m.current }

func (m *SSTableMergeIteratorRaw) SeekToFirst() {
	for _, it := range m.structure.Iterators() {
		it.SeekToFirst()
		m.structure.Update(it)
	}
	m.syncFromWinner()
}

func (m *SSTableMergeIteratorRaw) SeekToLast() {
	for _, it := range m.structure.Iterators() {
		it.SeekToLast()
		m.structure.Update(it)
	}
	m.syncFromWinner()
}

func (m *SSTableMergeIteratorRaw) Seek(target Record) {
	for _, it := range m.structure.Iterators() {
		it.Seek(target)
		m.structure.Update(it)
	}
	m.syncFromWinner()
}

func (m *SSTableMergeIteratorRaw) Next() {
	if !m.valid {
		return
	}
	winner := m.structure.Winner()
	if winner == nil {
		m.valid = false
		return
	}
	m.structure.Advance(winner)
	m.syncFromWinner()
}

func (m *SSTableMergeIteratorRaw) Prev() {
	m.Fail("SSTableMergeIteratorRaw.Prev")
}

func (m *SSTableMergeIteratorRaw) Err() error {
	if err := m.Unsupported.Err(); err != nil {
		return err
	}
	if m == nil || m.structure == nil {
		return nil
	}
	for _, it := range m.structure.Iterators() {
		if err := iterator.ErrOf(it); err != nil {
			return err
		}
	}
	return nil
}

func (m *SSTableMergeIteratorRaw) syncFromWinner() {
	winner := m.structure.Winner()
	if winner == nil || !winner.Valid() {
		m.current = nil
		m.valid = false
		return
	}
	rec := winner.Key()
	m.current = &rec
	m.valid = true
}

// SSTableMergeIterator uses SSTableMergeIteratorRaw logic and has special method advance for filtering
// filtering -> skipping older versions of the same key and if the newest version of key is tombstone skip that key completely
type SSTableMergeIterator struct {
	iterator.Unsupported
	raw     *SSTableMergeIteratorRaw
	current *Record
	valid   bool
	checker *ForwardRangeDelChecker
}

var _ iterator.Iterator[Record] = (*SSTableMergeIterator)(nil)

func NewSSTableMergeIterator(readers []*SSTableReader, mergeStructure byte) (*SSTableMergeIterator, error) {
	raw, err := NewSSTableMergeIteratorRaw(readers, mergeStructure)
	if err != nil {
		return nil, err
	}
	m := &SSTableMergeIterator{
		raw:     raw,
		checker: NewForwardRangeDelChecker(readers),
	}
	m.advance(nil)
	return m, nil
}

func (m *SSTableMergeIterator) Valid() bool {
	return m.valid
}

func (m *SSTableMergeIterator) Key() Record {
	return *m.current
}

func (m *SSTableMergeIterator) Value() Record {
	return *m.current
}

func (m *SSTableMergeIterator) SeekToFirst() {
	m.raw.SeekToFirst()
	m.checker.SeekToFirst()
	m.advance(nil)
}

func (m *SSTableMergeIterator) SeekToLast() {
	m.raw.SeekToFirst()
	var last *Record
	var prevKey []byte
	for m.raw.Valid() {
		rec := m.raw.Key()
		if rec.OpType != enums.OpTypeDel && !bytes.Equal(rec.Key, prevKey) {
			cp := rec
			last = &cp
			prevKey = rec.Key
		}
		m.skipCurrentKey()
	}
	if last == nil {
		m.valid = false
		return
	}
	m.current = last
	m.valid = true
}

func (m *SSTableMergeIterator) Seek(target Record) {
	m.raw.Seek(target)
	m.checker.Seek(target.Key)
	m.advance(nil)
}

func (m *SSTableMergeIterator) Next() {
	if !m.valid {
		return
	}
	prevKey := m.current.Key
	m.skipCurrentKey()
	m.advance(prevKey)
}

func (m *SSTableMergeIterator) Prev() {
	m.Fail("SSTableMergeIterator.Prev")
}

func (m *SSTableMergeIterator) Err() error {
	if err := m.Unsupported.Err(); err != nil {
		return err
	}
	if m == nil || m.raw == nil {
		return nil
	}
	return m.raw.Err()
}

func (m *SSTableMergeIterator) skipCurrentKey() {
	if !m.raw.Valid() {
		return
	}
	currentKey := append([]byte(nil), m.raw.Key().Key...)
	for m.raw.Valid() && bytes.Equal(m.raw.Key().Key, currentKey) {
		m.raw.Next()
	}
}

func (m *SSTableMergeIterator) advance(prevKey []byte) {
	for m.raw.Valid() {
		rec := m.raw.Key()
		if prevKey != nil && bytes.Equal(rec.Key, prevKey) {
			m.skipCurrentKey()
			continue
		}
		if rec.OpType == enums.OpTypeDel {
			prevKey = append([]byte(nil), rec.Key...)
			m.skipCurrentKey()
			continue
		}
		if m.checker.ShouldDelete(rec.Key, rec.SeqId) {
			prevKey = append([]byte(nil), rec.Key...)
			m.skipCurrentKey()
			continue
		}
		cp := rec
		m.current = &cp
		m.valid = true
		return
	}
	m.current = nil
	m.valid = false
}

// sstableIteratorSeekWrapper wraps SSTableMergeIterator to satisfy TypedSeekIterator
type sstableIteratorSeekWrapper struct {
	inner *SSTableMergeIterator
}

func (w *sstableIteratorSeekWrapper) Valid() bool   { return w.inner.Valid() }
func (w *sstableIteratorSeekWrapper) SeekToFirst()  { w.inner.SeekToFirst() }
func (w *sstableIteratorSeekWrapper) SeekToLast()   { w.inner.SeekToLast() }
func (w *sstableIteratorSeekWrapper) Next()         { w.inner.Next() }
func (w *sstableIteratorSeekWrapper) Key() Record   { return w.inner.Key() }
func (w *sstableIteratorSeekWrapper) Seek(r Record) { w.inner.Seek(r) }
func (w *sstableIteratorSeekWrapper) Err() error     { return w.inner.Err() }

// emptyEntryIterator is an always-invalid iterator returned when no readers match
type emptyEntryIterator struct{}

func (e emptyEntryIterator) Valid() bool           { return false }
func (e emptyEntryIterator) SeekToFirst()          {}
func (e emptyEntryIterator) SeekToLast()           {}
func (e emptyEntryIterator) Seek(_ iterator.Entry) {}
func (e emptyEntryIterator) Next()                 {}
func (e emptyEntryIterator) Prev()                 {}
func (e emptyEntryIterator) Key() iterator.Entry   { return iterator.Entry{} }
func (e emptyEntryIterator) Value() iterator.Entry { return iterator.Entry{} }
func (e emptyEntryIterator) Err() error             { return nil }
