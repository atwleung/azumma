-- Restore the previous Osaka database column definition.

ALTER TABLE signaling
MODIFY COLUMN created_at TIMESTAMP NULL DEFAULT NULL;
