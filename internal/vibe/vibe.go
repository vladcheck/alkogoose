// Package vibe owns vector-side vibe search: embedding inference,
// catalog (re)indexing and the vector/dict score blend. Rule-based
// matching stays in internal/gateway (vibe_dict.go); this package only
// adds the semantic layer on top and degrades to dict-only when no
// embedder or vector store is configured.
package vibe
