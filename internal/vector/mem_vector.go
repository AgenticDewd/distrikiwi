package vector

import (
	"errors" // Added this import
	"sort"
	"sync"
)

type MemVectorStore struct {
	mu      sync.RWMutex
	records []VectorRecord
}

func NewMemVectorStore() *MemVectorStore {
	return &MemVectorStore{
		records: make([]VectorRecord, 0),
	}
}

func (m *MemVectorStore) Upsert(key string, vector []float32, value []byte) error {
	if len(vector) == 0 {
		return ErrEmptyVector
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Deep copy slices to prevent external pointer modifications
	vectorCopy := make([]float32, len(vector))
	copy(vectorCopy, vector)

	valueCopy := make([]byte, len(value))
	copy(valueCopy, value)

	// Update existing key if it already exists
	for i, record := range m.records {
		if record.Key == key {
			m.records[i].Vector = vectorCopy
			m.records[i].Value = valueCopy
			return nil
		}
	}

	// Otherwise, append a new record
	m.records = append(m.records, VectorRecord{
		Key:    key,
		Vector: vectorCopy,
		Value:  valueCopy,
	})
	return nil
}

func (m *MemVectorStore) Search(query []float32, limit int, threshold float32) ([]SearchResult, error) {
	if len(query) == 0 {
		return nil, ErrEmptyVector
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	var hits []SearchResult

	// Linear scan (KNN): calculate similarity of query vector against all cached vectors
	for _, record := range m.records {
		sim, err := CosineSimiliarity(query, record.Vector)
		if err != nil {
			// Skip mismatches (e.g., if comparing vectors of different dimensions)
			if errors.Is(err, ErrDimensionMismatch) {
				continue
			}
			return nil, err
		}

		// Only retain matches above the user's similarity threshold
		if sim >= threshold {
			hits = append(hits, SearchResult{
				Key:        record.Key,
				Value:      record.Value,
				Similarity: sim,
			})
		}
	}

	// Sort hits in descending order (highest similarity first)
	sort.Slice(hits, func(i, j int) bool {
		return hits[i].Similarity > hits[j].Similarity
	})

	// Limit results to top K
	if len(hits) > limit {
		hits = hits[:limit]
	}

	return hits, nil
}

func (m *MemVectorStore) Close() error {
	return nil
}
