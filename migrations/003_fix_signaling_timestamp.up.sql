-- Azumma does not explicitly set created_at when inserting
-- signaling records. Ensure MySQL supplies the timestamp.
-- NULL timestamps can cause scan errors in Go's time.Time.

ALTER TABLE signaling
MODIFY COLUMN created_at TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP;
