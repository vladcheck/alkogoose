package vibe

// Blend weights for hybrid ranking, tuned on the vector golden eval (with
// ef_search fixed so SimilarProducts returns the full shortlist): the
// brief's 0.5/0.3/0.2 starters score 59/64 — vector similarity overrules
// the dictionary on cross-script loanwords (бордо/Bordeaux, мальбек/Malbec)
// and a few negation/abv cases. At 0.2/0.6/0.2 the main set is back at
// 64/64 while all 7 paraphrase cases still hit: on out-of-dict queries
// every product scores the same rule base, so any positive vector weight
// preserves vector order there.
const (
	BlendVecWeight    = 0.2
	BlendDictWeight   = 0.6
	BlendFilterWeight = 0.2
	// BlendDictNorm scales the raw rule score into [0,1]. The theoretical
	// ceiling is ~1.2 (text cap 0.6 + occasion 0.45 + base 0.1 + vintage
	// 0.05), but normalizing by it compresses the decisive single-word
	// gaps (0.2 raw -> 0.1 blend) below the vector spread between top
	// contenders, so a high-sim wrong-kind card overrules a real dict
	// lead on pure embedding noise (грушевый сидр topped mead). At 0.8 a
	// full tag-hit gap converts to 0.15 blend, so the dictionary keeps
	// its vote where it disagrees while tied (paraphrase) queries stay
	// purely vector-ordered.
	BlendDictNorm = 0.8
)

// BlendScores mixes cosine similarity (already [0,1]) with the normalized
// rule score. The filter term is a constant: products that fail filters
// never reach ranking, so survivors always contribute the full share.
func BlendScores(vecSim, dictRaw float64) float64 {
	v := min(max(vecSim, 0), 1)
	d := min(max(dictRaw/BlendDictNorm, 0), 1)

	return BlendVecWeight*v + BlendDictWeight*d + BlendFilterWeight*1.0
}

// CosineSim converts a pgvector cosine distance (<=>) into a similarity.
func CosineSim(dist float64) float64 {
	sim := 1 - dist
	if sim < 0 {
		return 0
	}
	if sim > 1 {
		return 1
	}

	return sim
}
