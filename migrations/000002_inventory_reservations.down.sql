-- Rollback inventory reservations and optimistic locking version column
-- Author: kevingeorge

DROP TABLE IF EXISTS inventory_reservations;
ALTER TABLE products DROP COLUMN IF EXISTS version;
