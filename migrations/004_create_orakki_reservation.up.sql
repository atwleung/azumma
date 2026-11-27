CREATE TABLE IF NOT EXISTS orakki_reservation (
    orakki_id VARCHAR(128) NOT NULL,
    owner_id VARCHAR(128) NOT NULL,
    rom_name VARCHAR(16) NOT NULL,
    reserved_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (orakki_id),
    UNIQUE KEY uq_orakki_reservation_owner (owner_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;
