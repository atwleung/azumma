package data

import (
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestMySQLSignalingFindByPeer(t *testing.T) {
	dsn := os.Getenv("ORAKSIL_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MySQL integration test DSN not configured")
	}

	db, err := sqlx.Connect("mysql", dsn)
	require.NoError(t, err)

	t.Cleanup(func() {
		db.Close()
	})

	// Temporary tables belong to a single MySQL connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	var database string
	require.NoError(t,
		db.Get(&database, "SELECT DATABASE()"))

	// Never create test fixtures in the production database.
	require.Equal(t, "reservation_test", database)

	// Refuse to proceed if a permanent signaling table exists.
	var permanentTables int
	require.NoError(t, db.Get(
		&permanentTables,
		`SELECT COUNT(*)
         FROM information_schema.tables
         WHERE table_schema = DATABASE()
           AND table_name = 'signaling'`,
	))
	require.Zero(t, permanentTables)

	_, err = db.Exec(`
        CREATE TEMPORARY TABLE signaling (
            id BIGINT NOT NULL AUTO_INCREMENT,
            token VARCHAR(24) NOT NULL,
            game_id BIGINT NOT NULL,
            player_id BIGINT NOT NULL,
            data VARCHAR(8196),
            created_at TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
            PRIMARY KEY (id)
        ) ENGINE=InnoDB
          CHARACTER SET utf8mb4
          COLLATE utf8mb4_unicode_ci
    `)
	require.NoError(t, err)

	_, err = db.Exec(`
        INSERT INTO signaling
            (id, game_id, player_id, token, data, created_at)
        VALUES
            (1, 65, 101, 'AAA', 'candidate-A', NULL),
            (2, 65, 102, 'AAA', 'candidate-B', NULL),
            (3, 66, 101, 'AAA', 'candidate-C', NULL),
            (4, 65, 101, 'aaa', 'candidate-D', NULL),
            (5, 65, 101, 'BBB', 'candidate-E', NULL),
            (6, 65, 101, 'AAA', 'candidate-F', NULL),
            (7, 65, 101, 'AAA', '', NULL),
            (8, 65, 101, 'AAA ', 'candidate-G', NULL),
            (9, 65, 101, 'NULLDATA', NULL, NULL)
    `)
	require.NoError(t, err)

	repo := &SignalingRepositoryMySqlImpl{DB: db}

	tests := []struct {
		name     string
		gameID   int64
		playerID int64
		token    string
		sinceID  int64
		wantIDs  []int64
		wantData []string
	}{
		{
			name:     "correct peer and ascending order",
			gameID:   65,
			playerID: 101,
			token:    "AAA",
			sinceID:  0,
			wantIDs:  []int64{1, 6, 7},
			wantData: []string{"candidate-A", "candidate-F", ""},
		},
		{
			name:     "same token different player",
			gameID:   65,
			playerID: 102,
			token:    "AAA",
			wantIDs:  []int64{2},
			wantData: []string{"candidate-B"},
		},
		{
			name:     "same player different game",
			gameID:   66,
			playerID: 101,
			token:    "AAA",
			wantIDs:  []int64{3},
			wantData: []string{"candidate-C"},
		},
		{
			name:     "case sensitive token",
			gameID:   65,
			playerID: 101,
			token:    "aaa",
			wantIDs:  []int64{4},
			wantData: []string{"candidate-D"},
		},
		{
			name:     "different token",
			gameID:   65,
			playerID: 101,
			token:    "BBB",
			wantIDs:  []int64{5},
			wantData: []string{"candidate-E"},
		},
		{
			name:     "trailing space is significant",
			gameID:   65,
			playerID: 101,
			token:    "AAA ",
			wantIDs:  []int64{8},
			wantData: []string{"candidate-G"},
		},
		{
			name:     "sequence cursor",
			gameID:   65,
			playerID: 101,
			token:    "AAA",
			sinceID:  1,
			wantIDs:  []int64{6, 7},
			wantData: []string{"candidate-F", ""},
		},
		{
			name:     "empty ICE completion marker",
			gameID:   65,
			playerID: 101,
			token:    "AAA",
			sinceID:  6,
			wantIDs:  []int64{7},
			wantData: []string{""},
		},
		{
			name:     "no newer records",
			gameID:   65,
			playerID: 101,
			token:    "AAA",
			sinceID:  7,
		},
		{
			name:     "unknown player",
			gameID:   65,
			playerID: 999,
			token:    "AAA",
		},
		{
			name:     "unknown game",
			gameID:   999,
			playerID: 101,
			token:    "AAA",
		},
		{
			name:     "unknown token",
			gameID:   65,
			playerID: 101,
			token:    "UNKNOWN",
		},
		{
			name:     "SQL injection like token",
			gameID:   65,
			playerID: 101,
			token:    "AAA' OR '1'='1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.FindByPeer(
				tt.gameID,
				tt.playerID,
				tt.token,
				tt.sinceID,
			)

			require.NoError(t, err)
			require.NotNil(t, got)
			require.Len(t, got, len(tt.wantIDs))

			for i, row := range got {
				require.NotNil(t, row)
				require.Equal(t, tt.wantIDs[i], row.Id)
				require.Equal(t, tt.gameID, row.GameId)
				require.Equal(t, tt.playerID, row.PlayerId)
				require.Equal(t, tt.token, row.Token)
				require.Equal(t, tt.wantData[i], row.Data)
			}

			t.Logf("matched records=%d", len(got))
		})
	}

	t.Run("NULL data fails closed", func(t *testing.T) {
		got, err := repo.FindByPeer(
			65, 101, "NULLDATA", 0,
		)

		require.Error(t, err)
		require.Nil(t, got)
	})

	t.Run("mixed valid and NULL data fails closed", func(t *testing.T) {
		_, err := db.Exec(`
            INSERT INTO signaling
                (id, game_id, player_id, token, data)
            VALUES
                (10, 65, 101, 'AAA', NULL)
        `)
		require.NoError(t, err)

		got, err := repo.FindByPeer(
			65, 101, "AAA", 0,
		)

		require.Error(t, err)
		require.Nil(t, got)
	})

	t.Run("repository database failure", func(t *testing.T) {
		require.NoError(t, db.Close())

		got, err := repo.FindByPeer(
			65, 101, "AAA", 0,
		)

		require.Error(t, err)
		require.Nil(t, got)
	})
}

// Compile-time verification of the repository contract.
var _ models.SignalingRepository = (*SignalingRepositoryMySqlImpl)(nil)
