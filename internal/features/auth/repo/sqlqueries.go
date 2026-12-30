package repo

// users

const emailExistsQuery = `
SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)`

const findUserByEmailQuery = `
SELECT id, email, is_blocked
FROM users
WHERE email = $1`

const spendSignupCodeQuery = `
UPDATE auth_tokens
SET used_at = now()
WHERE id = $1 AND used_at IS NULL`

const createUserQuery = `
INSERT INTO users (username, email, email_verified_at)
VALUES ($1, $2, now())`

// tokens

const saveSignupCodeQuery = `
INSERT INTO auth_tokens (email, purpose, token_hash, expires_at)
VALUES ($1, 'signup_otp', $2, now() + $3::interval)`

const saveLoginLinkQuery = `
INSERT INTO auth_tokens (email, purpose, token_hash, expires_at)
VALUES ($1, 'login_link', $2, now() + $3::interval)`

const useCodeAttemptQuery = `
UPDATE auth_tokens
SET attempts = attempts + 1
WHERE id = (
    SELECT id
    FROM auth_tokens
    WHERE email = $1 AND purpose = 'signup_otp'
    ORDER BY created_at DESC
    LIMIT 1
)
AND used_at IS NULL
AND expires_at > now()
AND attempts < $2
RETURNING id, token_hash`

// sessions

const spendLoginLinkQuery = `
UPDATE auth_tokens
SET used_at = now()
WHERE token_hash = $1
  AND purpose = 'login_link'
  AND used_at IS NULL
  AND expires_at > now()
RETURNING email`

const updateLastLoginQuery = `
UPDATE users
SET last_login_at = now()
WHERE email = $1 AND NOT is_blocked
RETURNING id`

const createSessionQuery = `
INSERT INTO sessions (user_id, token_hash, ip_address, user_agent, expires_at)
VALUES ($1, $2, $3, $4, $5)`

const findSessionUserQuery = `
SELECT u.id, s.id, u.email, u.username
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1
  AND s.expires_at > now()
  AND NOT u.is_blocked`

const deleteSessionQuery = `
DELETE FROM sessions WHERE id = $1`

const deleteUserSessionsQuery = `
DELETE FROM sessions WHERE user_id = $1`
