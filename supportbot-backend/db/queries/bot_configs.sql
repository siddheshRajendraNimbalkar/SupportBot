-- name: CreateBotConfig :one
INSERT INTO bot_configs (
    bot_id, bot_name, company_name, greeting, tone, style_notes, response_rules,
    out_of_scope_reply, escalation_contact, language, similarity_threshold, version
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 1
)
RETURNING bot_id, bot_name, company_name, greeting, tone, style_notes, response_rules,
          out_of_scope_reply, escalation_contact, language, similarity_threshold,
          version, updated_at;

-- name: GetBotConfig :one
SELECT bot_id, bot_name, company_name, greeting, tone, style_notes, response_rules,
       out_of_scope_reply, escalation_contact, language, similarity_threshold,
       version, updated_at
FROM bot_configs
WHERE bot_id = $1;

-- name: UpdateBotConfig :one
UPDATE bot_configs
SET bot_name = $2,
    company_name = $3,
    greeting = $4,
    tone = $5,
    style_notes = $6,
    response_rules = $7,
    out_of_scope_reply = $8,
    escalation_contact = $9,
    language = $10,
    similarity_threshold = $11,
    version = version + 1,
    updated_at = NOW()
WHERE bot_id = $1
RETURNING bot_id, bot_name, company_name, greeting, tone, style_notes, response_rules,
          out_of_scope_reply, escalation_contact, language, similarity_threshold,
          version, updated_at;
