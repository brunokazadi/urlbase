-- 002-user-auth: add the password verifier to accounts.
-- Nullable: an account created via OAuth (Google/GitHub) has no password;
-- an account may carry any combination of OAuth identities and a password.
-- bcrypt hash string (cost 12, salt embedded); never the plain-text password.
ALTER TABLE accounts ADD COLUMN password_hash text;

-- Reuse the existing UNIQUE(email) constraint for the one-account-per-email
-- invariant (FR-019). No new index: lookups are by email, then password_hash
-- is read on the matched row only.
