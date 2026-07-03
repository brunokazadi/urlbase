-- 002-user-auth: drop the password verifier column (reverts 0002).
ALTER TABLE accounts DROP COLUMN IF EXISTS password_hash;
