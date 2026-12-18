-- name: CreateUser :one
    INSERT INTO users (completename, email, password, createat, lastlogin, usertype, repeticao_espacada_minutos) 
    VALUES ($1, $2, $3, $4, $5, $6, $7)
    RETURNING *;
        
-- name: OnLoginCheckEmailAndPasswordId :one
    SELECT id FROM users WHERE email = $1 AND password = $2;
    
-- name: OnLoginCheckEmailAndPasswordUser :one
    SELECT id, completename, email, password, createat, lastlogin, usertype, repeticao_espacada_minutos, email_confirmed FROM users WHERE email = $1;

-- name: GetUserById :one
    SELECT id, completename, email, password, createat, lastlogin, usertype, repeticao_espacada_minutos, email_confirmed FROM users WHERE id = $1;

-- name: UpdateUserRepeticao :one
    UPDATE users
    SET repeticao_espacada_minutos = $2
    WHERE id = $1
    RETURNING *;

-- name: UpdateUserPassword :exec
    UPDATE users
    SET password = $2
    WHERE id = $1;

-- name: SetUserEmailConfirmed :exec
    UPDATE users
    SET email_confirmed = true
    WHERE id = $1;

-- name: GetUserEmailStatus :one
    SELECT id, completename, email, email_confirmed FROM users WHERE id = $1;
