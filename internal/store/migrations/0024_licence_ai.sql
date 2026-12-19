-- library.db, schema version 24.
-- The AI rule of a licence (T117, ADR 0011 addendum): ai_use is 'allowed', 'local' (only a model on this computer) or
-- 'none' (never sent to a model); NULL means "from the kind". ai_words holds the words about AI that the rights text
-- contained, word for word. ai_confirmed is the date (YYYY-MM-DD) the person confirmed they have permission from the
-- rights holder to send more than the kind gives; NULL when they did not.

ALTER TABLE licences ADD COLUMN ai_use TEXT CHECK (ai_use IN ('allowed', 'local', 'none'));
ALTER TABLE licences ADD COLUMN ai_words TEXT;
ALTER TABLE licences ADD COLUMN ai_confirmed TEXT;

PRAGMA user_version = 24;
