-- +goose Up
-- 0002: columns needed for full Store parity + relax orders owner FK.
--
-- media.bytes holds uploaded object bytes (NULL = no bytes yet, which maps
-- to UploadBlob-not-found semantics). 5 MiB size guard stays app-level.
ALTER TABLE media ADD COLUMN bytes BYTEA;

-- profiles.age_verified / avatar_url persist Memory Profile fields that have
-- no column in 0001 (gateway reads age_verified on /v1/me and profile views).
ALTER TABLE profiles ADD COLUMN age_verified BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE profiles ADD COLUMN avatar_url TEXT NOT NULL DEFAULT '';

-- products.photo_urls persists catalog photo URL strings (static /img paths
-- and /v1/uploads/<id>/blob URLs). product_photos stays for real media links.
ALTER TABLE products ADD COLUMN photo_urls TEXT[] NOT NULL DEFAULT '{}';

-- Memory.DeleteUser hard-deletes the account while orders survive under the
-- same user_id (OrdersOf still lists them). The 0001 FK would reject that,
-- so the constraint goes; the column and its index stay.
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_user_id_fkey;

-- object_key is the client-provided filename, not a storage key: two users
-- uploading "a.png" must both succeed (Memory parity), so the 0001 UNIQUE goes.
ALTER TABLE media DROP CONSTRAINT IF EXISTS media_object_key_key;

-- Memory treats e-mail as case-insensitive (lower() index); 0001 only has a
-- case-sensitive UNIQUE. Keep both: exact dup hits either, case-folded dup
-- hits the new index. Both map to ErrConflict in the store.
CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_uniq ON users (lower(email));

-- +goose Down
-- Down migration for 0002. NOTE: re-adding orders_user_id_fkey validates
-- against existing rows and fails if DeleteUser left orders behind (which is
-- the intended durable behavior). Only roll back on databases without such
-- orphaned order rows. Likewise, re-adding media_object_key_key fails if
-- duplicate filenames were uploaded under 0002 (which 0002 permits).
ALTER TABLE orders ADD CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE media ADD CONSTRAINT media_object_key_key UNIQUE (object_key);
DROP INDEX IF EXISTS users_email_lower_uniq;
ALTER TABLE products DROP COLUMN IF EXISTS photo_urls;
ALTER TABLE profiles DROP COLUMN IF EXISTS avatar_url;
ALTER TABLE profiles DROP COLUMN IF EXISTS age_verified;
ALTER TABLE media DROP COLUMN IF EXISTS bytes;
