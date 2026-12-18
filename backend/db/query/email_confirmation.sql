-- name: UpsertEmailConfirmation :exec
    INSERT INTO email_confirmation (user_id, token_hash, createat, expires_at)
    VALUES ($1, $2, $3, $4)
    ON CONFLICT (user_id) DO UPDATE
    SET token_hash = EXCLUDED.token_hash, createat = EXCLUDED.createat, expires_at = EXCLUDED.expires_at;

-- name: GetEmailConfirmationByUser :one
    SELECT user_id, token_hash, createat, expires_at FROM email_confirmation WHERE user_id = $1;

-- name: GetEmailConfirmationByToken :one
    SELECT user_id, token_hash, createat, expires_at FROM email_confirmation WHERE token_hash = $1;

-- name: DeleteEmailConfirmation :exec
    DELETE FROM email_confirmation WHERE user_id = $1;
