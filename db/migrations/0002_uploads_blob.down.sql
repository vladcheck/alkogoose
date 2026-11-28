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
