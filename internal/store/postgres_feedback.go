package store

import "github.com/google/uuid"

// Feedbacks returns all recorded feedback oldest-first.
func (p *Postgres) Feedbacks() []Feedback {
	rows, err := p.pool.Query(
		pgCtx(),
		`SELECT request_id,product_id::text,user_id::text,rating FROM recommendation_feedback ORDER BY created_at,id`,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Feedback
	for rows.Next() {
		var f Feedback
		var userID *string
		err := rows.Scan(&f.RequestID, &f.ProductID, &userID, &f.Rating)
		if err != nil {
			return out
		}
		if userID != nil {
			f.UserID = *userID
		}
		out = append(out, f)
	}

	return out
}

// ListOccasions returns DB rows, or the static trio when the table is empty.
func (p *Postgres) ListOccasions() []Occasion {
	rows, err := p.pool.Query(pgCtx(), `SELECT slug,title FROM occasions ORDER BY slug`)
	if err != nil {
		return defaultOccasions
	}
	defer rows.Close()
	var out []Occasion
	for rows.Next() {
		var o Occasion
		err = rows.Scan(&o.Slug, &o.Title)
		if err != nil {
			return out
		}
		out = append(out, o)
	}
	if len(out) == 0 {
		return defaultOccasions
	}

	return out
}

// RecordFeedback persists one rating; unknown products are skipped (the
// recommendation_feedback FK requires a real product; gateway pre-validates).
func (p *Postgres) RecordFeedback(f Feedback) {
	ctx := pgCtx()
	var one int
	err := p.pool.QueryRow(ctx, `SELECT 1 FROM products WHERE id=$1::uuid`, uuidOrNil(f.ProductID)).
		Scan(&one)
	if err != nil {
		return
	}
	var userID any
	err = p.pool.QueryRow(ctx, `SELECT id FROM users WHERE id=$1::uuid`, uuidOrNil(f.UserID)).
		Scan(&one)
	if err == nil {
		userID = f.UserID
	}
	// Feedback logging is best-effort.
	_, _ = p.pool.Exec(ctx,
		`INSERT INTO recommendation_feedback(id,request_id,product_id,user_id,rating,created_at)
		 VALUES($1::uuid,$2,$3::uuid,$4::uuid,$5,now())`,
		uuid.NewString(), f.RequestID, uuidOrNil(f.ProductID), userID, f.Rating)
}
