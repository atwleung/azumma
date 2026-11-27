package drivers

import (
	"database/sql"
	"errors"
	"log"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

var ErrReservationStoreUnavailable = errors.New(
	"emulator reservation store unavailable",
)

type MySQLReservationStore struct {
	db *sqlx.DB
}

var _ ReservationStore = (*MySQLReservationStore)(nil)

func NewMySQLReservationStore(
	db *sqlx.DB,
) *MySQLReservationStore {
	return &MySQLReservationStore{db: db}
}

func (s *MySQLReservationStore) Reserve(
	instanceID, ownerID, romName string,
) error {
	_, err := s.db.Exec(`
        INSERT INTO orakki_reservation
            (orakki_id, owner_id, rom_name)
        VALUES (?, ?, ?)
    `, instanceID, ownerID, romName)

	if err == nil {
		return nil
	}

	var mysqlErr *mysql.MySQLError

	if errors.As(err, &mysqlErr) &&
		mysqlErr.Number == 1062 {
		return ErrInstanceOccupied
	}

	log.Printf("emulator reservation failed: %v", err)
	return ErrReservationStoreUnavailable
}

func (s *MySQLReservationStore) ValidateOwnership(
	instanceID, ownerID string,
) error {
	var found int

	err := s.db.Get(&found, `
        SELECT 1
        FROM orakki_reservation
        WHERE orakki_id = ?
          AND owner_id = ?
        LIMIT 1
    `, instanceID, ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrOwnershipMismatch
	}

	if err != nil {
		log.Printf("emulator ownership lookup failed: %v", err)
		return ErrReservationStoreUnavailable
	}

	return nil
}
