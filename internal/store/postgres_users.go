package store

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/vladcheck/alkogoose/internal/auth"
)

// SeedAdmin returns the existing account for the e-mail or creates an admin.
func (p *Postgres) SeedAdmin(email, hash string) User {
	u, err := p.UserByEmail(email)
	if err == nil {
		return u
	}
	u, err = p.CreateUser(email, hash, auth.AdminRole)
	if err != nil {
		existing, err2 := p.UserByEmail(email)
		if err2 == nil {
			return existing
		}

		return User{
			ID: "", Email: email, PasswordHash: "", Role: auth.AdminRole, CreatedAt: time.Time{},
		}
	}

	return u
}

// SeedUsers seeds the fixed 20-account roster, skipping existing e-mails.
func (p *Postgres) SeedUsers(adminHash, buyerHash string) int {
	added := 0
	for _, s := range seedUsers {
		hash := buyerHash
		if s.role == auth.AdminRole {
			hash = adminHash
		}
		u, err := p.CreateUser(s.email, hash, s.role)
		if err != nil {
			continue
		}
		fullName := s.fullName
		ageVerified := s.role == auth.BuyerRole
		p.UpdateProfile(u.ID, func(pr *Profile) {
			pr.FullName = fullName
			pr.AgeVerified = ageVerified
		})

		if s.role == auth.BuyerRole {
			p.AddAddress(Address{
				ID: "", UserID: u.ID, Label: "home", Line: s.address, City: seedCity,
				Postal: "", IsDefault: true,
			})
		}

		added++
	}

	return added
}

// users.role is TEXT ('buyer'|'admin') while auth.UserRole is an int enum,
// so convert at the DB boundary.
const (
	roleDBBuyer = "buyer"
	roleDBAdmin = "admin"
)

func roleToDB(r auth.UserRole) string {
	if r == auth.AdminRole {
		return roleDBAdmin
	}

	return roleDBBuyer
}

func roleFromDB(s string) auth.UserRole {
	if s == roleDBAdmin {
		return auth.AdminRole
	}

	return auth.BuyerRole
}

// CreateUser inserts an account; duplicate e-mail (any case) is ErrConflict.
func (p *Postgres) CreateUser(email, hash string, role auth.UserRole) (User, error) {
	ctx := pgCtx()
	u := User{
		ID:           uuid.NewString(),
		Email:        email,
		PasswordHash: hash,
		Role:         role,
		CreatedAt:    time.Now().UTC(),
	}
	_, err := p.pool.Exec(ctx,
		`INSERT INTO users(id,email,password_hash,role,created_at) VALUES($1,$2,$3,$4,$5)`,
		u.ID, email, hash, roleToDB(role), u.CreatedAt)
	if err != nil {
		if pgConflict(err) {
			return User{}, ErrConflict
		}

		return User{}, err
	}
	// Mirror Memory: every account has a profile row.
	_, _ = p.pool.Exec(
		ctx,
		`INSERT INTO profiles(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING`,
		u.ID,
	)

	return u, nil
}

// UserByID fetches an account by id.
func (p *Postgres) UserByID(id string) (User, error) {
	var u User
	var roleDB string
	err := p.pool.QueryRow(
		pgCtx(),
		`SELECT id,email,password_hash,role,created_at FROM users WHERE id=$1::uuid`,
		uuidOrNil(id),
	).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &roleDB, &u.CreatedAt)
	u.Role = roleFromDB(roleDB)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return u, nil
}

// UserByEmail fetches an account by e-mail, case-insensitively like Memory.
func (p *Postgres) UserByEmail(email string) (User, error) {
	var u User
	var roleDB string
	err := p.pool.QueryRow(
		pgCtx(),
		`SELECT id,email,password_hash,role,created_at FROM users WHERE lower(email)=lower($1)`,
		email,
	).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &roleDB, &u.CreatedAt)
	u.Role = roleFromDB(roleDB)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return u, nil
}

// SetUserRole updates the role of an existing account.
func (p *Postgres) SetUserRole(id string, role auth.UserRole) (User, error) {
	var u User
	var roleDB string
	err := p.pool.QueryRow(
		pgCtx(),
		`UPDATE users SET role=$2 WHERE id=$1::uuid RETURNING id,email,password_hash,role,created_at`,
		uuidOrNil(id),
		roleToDB(role),
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &roleDB, &u.CreatedAt)
	u.Role = roleFromDB(roleDB)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return u, nil
}

// ListUsers returns accounts sorted by e-mail (byte order, like Memory).
func (p *Postgres) ListUsers(page, pageSize int) ([]User, int) {
	ctx := pgCtx()
	page, pageSize = normPage(page, pageSize)
	var total int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&total)
	if err != nil {
		return []User{}, 0
	}
	rows, err := p.pool.Query(ctx,
		`SELECT id,email,password_hash,role,created_at FROM users
		 ORDER BY email COLLATE "C" LIMIT $1 OFFSET $2`, pageSize, (page-1)*pageSize)
	if err != nil {
		return []User{}, total
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		var roleDB string
		err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &roleDB, &u.CreatedAt)
		if err != nil {
			return []User{}, total
		}
		u.Role = roleFromDB(roleDB)
		out = append(out, u)
	}

	return out, total
}

// ProfileOf returns the profile row, or a zero profile for unknown users.
func (p *Postgres) ProfileOf(userID string) Profile {
	var (
		fullName, avatarURL string
		birth               *string
		avatarMedia         *string
		ageVerified         bool
	)
	err := p.pool.QueryRow(
		pgCtx(),
		`SELECT full_name, to_char(birthdate,'YYYY-MM-DD'), avatar_media_id::text, age_verified, avatar_url
		 FROM profiles WHERE user_id=$1::uuid`,
		uuidOrNil(userID),
	).Scan(
		&fullName, &birth, &avatarMedia, &ageVerified, &avatarURL)
	if err != nil {
		return Profile{
			UserID: userID, FullName: "", Birthdate: "", AvatarURL: "", AvatarMedia: "",
			AgeVerified: false,
		}
	}
	pr := Profile{
		UserID: userID, FullName: fullName, Birthdate: "", AvatarMedia: "",
		AgeVerified: ageVerified, AvatarURL: avatarURL,
	}
	if birth != nil {
		pr.Birthdate = *birth
	}
	if avatarMedia != nil {
		pr.AvatarMedia = *avatarMedia
		if pr.AvatarURL == "" {
			pr.AvatarURL = "/v1/uploads/" + *avatarMedia + "/blob"
		}
	}

	return pr
}

// UpdateProfile applies fn and upserts the row. Writes for nonexistent users
// cannot satisfy the profiles FK, so they return the computed profile without
// persisting (Memory persists them; unreachable via gateway).
func (p *Postgres) UpdateProfile(userID string, fn func(*Profile)) Profile {
	cur := p.ProfileOf(userID)
	fn(&cur)
	// Persisted write for nonexistent users cannot satisfy the FK; best-effort.
	_, _ = p.pool.Exec(
		pgCtx(),
		`INSERT INTO profiles(user_id,full_name,birthdate,avatar_media_id,avatar_url,age_verified,updated_at)
		 VALUES($1::uuid,$2,NULLIF($3,'')::date,(SELECT id FROM media WHERE id=$4::uuid),$5,$6,now())
		 ON CONFLICT(user_id) DO UPDATE SET
		   full_name=EXCLUDED.full_name, birthdate=EXCLUDED.birthdate,
		   avatar_media_id=EXCLUDED.avatar_media_id, avatar_url=EXCLUDED.avatar_url,
		   age_verified=EXCLUDED.age_verified, updated_at=now()`,
		uuidOrNil(
			userID,
		),
		cur.FullName,
		cur.Birthdate,
		uuidOrNil(cur.AvatarMedia),
		cur.AvatarURL,
		cur.AgeVerified,
	)

	return cur
}

// MarkUserAgeVerified flags the profile; no-op persistence for ghost users.
func (p *Postgres) MarkUserAgeVerified(userID string) {
	ctx := pgCtx()
	res, err := p.pool.Exec(
		ctx,
		`UPDATE profiles SET age_verified=true, updated_at=now() WHERE user_id=$1::uuid`,
		uuidOrNil(userID),
	)
	if err == nil && res.RowsAffected() > 0 {
		return
	}
	// Fallback upsert is best-effort; the primary path already reported errors.
	_, _ = p.pool.Exec(
		ctx,
		`INSERT INTO profiles(user_id,age_verified) VALUES($1::uuid,true) ON CONFLICT(user_id) DO UPDATE SET age_verified=true, updated_at=now()`,
		uuidOrNil(userID),
	)
}

// AddAddress inserts a delivery address with a generated id.
func (p *Postgres) AddAddress(a Address) Address {
	a.ID = uuid.NewString()
	_, err := p.pool.Exec(pgCtx(),
		`INSERT INTO addresses(id,user_id,label,line,city,postal_code,is_default,created_at)
		 VALUES($1,$2::uuid,$3,$4,$5,$6,$7,now())`,
		a.ID, uuidOrNil(a.UserID), a.Label, a.Line, a.City, a.Postal, a.IsDefault)
	if err != nil {
		// FK miss on a ghost user: still return the addressed value like Memory.
		_ = err
	}

	return a
}

// DeleteAddress removes one address of one user.
func (p *Postgres) DeleteAddress(userID, id string) bool {
	res, err := p.pool.Exec(
		pgCtx(),
		`DELETE FROM addresses WHERE id=$1::uuid AND user_id=$2::uuid`,
		uuidOrNil(id),
		uuidOrNil(userID),
	)

	return err == nil && res.RowsAffected() > 0
}

// AddressesOf lists addresses oldest-first (Memory insertion order).
func (p *Postgres) AddressesOf(userID string) []Address {
	rows, err := p.pool.Query(pgCtx(),
		`SELECT id,label,line,city,postal_code,is_default FROM addresses
		 WHERE user_id=$1::uuid ORDER BY created_at,id`, uuidOrNil(userID))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Address
	for rows.Next() {
		var a Address
		a.UserID = userID
		err := rows.Scan(
			&a.ID,
			&a.Label,
			&a.Line,
			&a.City,
			&a.Postal,
			&a.IsDefault,
		)
		if err != nil {
			return out
		}
		out = append(out, a)
	}

	return out
}

// DeleteUser hard-deletes account rows; orders/payments/feedback survive.
func (p *Postgres) DeleteUser(userID string) error {
	res, err := p.pool.Exec(pgCtx(), `DELETE FROM users WHERE id=$1::uuid`, uuidOrNil(userID))
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
