package data

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/oraksil/azumma/internal/domain/models"
)

// Deterministic SQL result.
type playerTestSQLResult struct {
	id      int64
	idErr   error
	idCalls int
}

func (r *playerTestSQLResult) LastInsertId() (int64, error) {
	r.idCalls++
	return r.id, r.idErr
}

func (r *playerTestSQLResult) RowsAffected() (int64, error) {
	return 1, nil
}

// Test-local SQL connection.
type playerTestSQLConn struct {
	result    *playerTestSQLResult
	execErr   error
	execCalls int
	query     string
}

func (c *playerTestSQLConn) Prepare(
	query string,
) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}

func (c *playerTestSQLConn) Close() error {
	return nil
}

func (c *playerTestSQLConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (c *playerTestSQLConn) ExecContext(
	ctx context.Context,
	query string,
	args []driver.NamedValue,
) (driver.Result, error) {
	c.execCalls++
	c.query = query

	if c.execErr != nil {
		return nil, c.execErr
	}

	return c.result, nil
}

// Connector avoids global sql.Register state.
type playerTestSQLConnector struct {
	conn *playerTestSQLConn
}

func (c *playerTestSQLConnector) Connect(
	ctx context.Context,
) (driver.Conn, error) {
	return c.conn, nil
}

func (c *playerTestSQLConnector) Driver() driver.Driver {
	return &playerTestSQLDriver{}
}

type playerTestSQLDriver struct{}

func (d *playerTestSQLDriver) Open(
	name string,
) (driver.Conn, error) {
	return nil, errors.New("unexpected driver Open")
}

func TestPlayerRepositoryGeneratedIdentity(t *testing.T) {
	idErr := errors.New("generated ID unavailable")
	execErr := errors.New("SQL execution failed")

	tests := []struct {
		name            string
		initialID       int64
		generatedID     int64
		generatedErr    error
		execErr         error
		wantErr         bool
		wantSpecificErr error
		wantID          int64
		wantIDCalls     int
		wantQuery       string
	}{
		{
			name:        "successful insert",
			generatedID: 101,
			wantID:      101,
			wantIDCalls: 1,
			wantQuery:   "INSERT INTO player",
		},
		{
			name:            "SQL execution failure",
			execErr:         execErr,
			wantErr:         true,
			wantSpecificErr: execErr,
			wantQuery:       "INSERT INTO player",
		},
		{
			name:            "zero ID with driver error",
			generatedErr:    idErr,
			wantErr:         true,
			wantSpecificErr: idErr,
			wantIDCalls:     1,
			wantQuery:       "INSERT INTO player",
		},
		{
			name:            "positive ID with driver error",
			generatedID:     101,
			generatedErr:    idErr,
			wantErr:         true,
			wantSpecificErr: idErr,
			wantIDCalls:     1,
			wantQuery:       "INSERT INTO player",
		},
		{
			name:        "zero ID without driver error",
			wantErr:     true,
			wantIDCalls: 1,
			wantQuery:   "INSERT INTO player",
		},
		{
			name:        "negative ID without driver error",
			generatedID: -1,
			wantErr:     true,
			wantIDCalls: 1,
			wantQuery:   "INSERT INTO player",
		},
		{
			name:         "existing player update",
			initialID:    101,
			generatedErr: idErr,
			wantID:       101,
			wantQuery:    "UPDATE player",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &playerTestSQLResult{
				id:    tt.generatedID,
				idErr: tt.generatedErr,
			}

			conn := &playerTestSQLConn{
				result:  result,
				execErr: tt.execErr,
			}

			rawDB := sql.OpenDB(
				&playerTestSQLConnector{
					conn: conn,
				},
			)

			db := sqlx.NewDb(rawDB, "mysql")
			defer db.Close()

			repo := &PlayerRepositoryMySqlImpl{
				DB: db,
			}

			input := &models.Player{
				Id:   tt.initialID,
				Name: "Alex",
			}

			player, err := repo.Save(input)

			if tt.wantErr {
				if err == nil {
					t.Error("expected repository error")
				}

				if player != nil {
					t.Error("failed save returned player")
				}

				if input.Id != tt.initialID {
					t.Error("failed save mutated player ID")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}

				if player == nil {
					t.Error("expected persisted player")
				} else if player.Id != tt.wantID {
					t.Errorf(
						"player ID: got %d, want %d",
						player.Id,
						tt.wantID,
					)
				}

				if input.Id != tt.wantID {
					t.Error("input player ID not updated")
				}
			}

			if tt.wantSpecificErr != nil &&
				!errors.Is(err, tt.wantSpecificErr) {
				t.Error("original SQL error not propagated")
			}

			if conn.execCalls != 1 {
				t.Errorf(
					"SQL executions: got %d, want 1",
					conn.execCalls,
				)
			}

			if !strings.HasPrefix(
				conn.query,
				tt.wantQuery,
			) {
				t.Errorf(
					"unexpected SQL operation: %s",
					conn.query,
				)
			}

			if result.idCalls != tt.wantIDCalls {
				t.Errorf(
					"LastInsertId calls: got %d, want %d",
					result.idCalls,
					tt.wantIDCalls,
				)
			}
		})
	}
}
