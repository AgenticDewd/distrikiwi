package vector

import (
	"bytes"
	"errors"
	"sync"
	"testing"
)

func TestMemVectorStore_Upsert(t *testing.T) {
	store := NewMemVectorStore()

	// 1. Test empty vector rejection
	err := store.Upsert("key1", []float32{}, []byte("val1"))
	if !errors.Is(err, ErrEmptyVector) {
		t.Fatalf("expected ErrEmptyVector, got: %v", err)
	}

	// 2. Test successful insert
	vec := []float32{1.0, 0.0, 0.0}
	val := []byte("val1")
	err = store.Upsert("key1", vec, val)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 3. Test deep-copy protection
	// Mutating the input slices outside should NOT affect stored data
	vec[0] = 999.0
	val[0] = 'X'

	results, err := store.Search([]float32{1.0, 0.0, 0.0}, 1, 0.9)
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !bytes.Equal(results[0].Value, []byte("val1")) {
		t.Errorf("slice was not deep-copied; stored value corrupted to '%s'", string(results[0].Value))
	}

	// 4. Test key update (overwrite)
	err = store.Upsert("key1", []float32{0.0, 1.0, 0.0}, []byte("updated_val"))
	if err != nil {
		t.Fatalf("failed to update key: %v", err)
	}

	// Search for the updated vector
	results, err = store.Search([]float32{0.0, 1.0, 0.0}, 1, 0.9)
	if err != nil || len(results) != 1 {
		t.Fatalf("expected 1 result for updated key, got %d", len(results))
	}
	if string(results[0].Value) != "updated_val" {
		t.Errorf("expected 'updated_val', got '%s'", string(results[0].Value))
	}
}

func TestMemVectorStore_SearchLogic(t *testing.T) {
	store := NewMemVectorStore()

	// Seed vectors representing three topics:
	// A: [1.0, 0.0, 0.0]
	// B: [0.9, 0.1, 0.0] (Very close to A)
	// C: [0.0, 1.0, 0.0] (Orthogonal to A, completely different topic)
	_ = store.Upsert("A", []float32{1.0, 0.0, 0.0}, []byte("valA"))
	_ = store.Upsert("B", []float32{0.9, 0.1, 0.0}, []byte("valB"))
	_ = store.Upsert("C", []float32{0.0, 1.0, 0.0}, []byte("valC"))

	query := []float32{1.0, 0.0, 0.0}

	// 1. Empty query rejection
	_, err := store.Search([]float32{}, 10, 0.5)
	if !errors.Is(err, ErrEmptyVector) {
		t.Fatalf("expected ErrEmptyVector for empty query, got: %v", err)
	}

	// 2. Threshold filtering (threshold = 0.8 should match A and B, but drop C)
	hits, err := store.Search(query, 10, 0.8)
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("expected 2 hits above 0.8 threshold, got %d", len(hits))
	}

	// 3. Sorting order (highest similarity score must be index 0)
	if hits[0].Key != "A" {
		t.Errorf("expected closest hit to be 'A', got '%s'", hits[0].Key)
	}
	if hits[1].Key != "B" {
		t.Errorf("expected second hit to be 'B', got '%s'", hits[1].Key)
	}
	if hits[0].Similarity < hits[1].Similarity {
		t.Errorf("results not sorted descending: %f < %f", hits[0].Similarity, hits[1].Similarity)
	}

	// 4. Top-K limit truncation (limit = 1 should return only A)
	limitedHits, err := store.Search(query, 1, 0.8)
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(limitedHits) != 1 {
		t.Fatalf("expected 1 hit with limit=1, got %d", len(limitedHits))
	}
	if limitedHits[0].Key != "A" {
		t.Errorf("expected 'A', got '%s'", limitedHits[0].Key)
	}
}

func TestMemVectorStore_DimensionMismatch(t *testing.T) {
	store := NewMemVectorStore()

	// Insert a 3-dimensional vector
	_ = store.Upsert("vec3d", []float32{1.0, 0.0, 0.0}, []byte("val"))

	// Search with a 2-dimensional vector: should skip gracefully without failing or panicking
	hits, err := store.Search([]float32{1.0, 0.0}, 5, 0.5)
	if err != nil {
		t.Fatalf("expected graceful skip on dimension mismatch, got error: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("expected 0 hits due to dimension mismatch, got %d", len(hits))
	}
}

func TestMemVectorStore_Concurrency(t *testing.T) {
	store := NewMemVectorStore()
	var wg sync.WaitGroup

	numWriters := 20
	numReaders := 50

	// Concurrent Writers
	for i := 0; i < numWriters; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			vec := []float32{float32(id), 1.0, 0.0}
			_ = store.Upsert("shared_key", vec, []byte("data"))
		}(i)
	}

	// Concurrent Readers
	for i := 0; i < numReaders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = store.Search([]float32{1.0, 1.0, 0.0}, 5, 0.0)
		}()
	}

	wg.Wait()
}
