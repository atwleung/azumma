package data

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/oraksil/azumma/internal/domain/models"
	"github.com/stretchr/testify/require"
)

func TestMySQLSignalingOutOfOrderCommit(t *testing.T) {
	dsn := os.Getenv("ORAKSIL_TEST_MYSQL_DSN")

	if dsn == "" {
		t.Skip("MySQL integration test DSN not configured")
	}

	if os.Getenv("ORAKSIL_TEST_SHARED_TABLE") != "1" {
		t.Skip("Shared-table experiment not explicitly enabled")
	}

	// Each pool is restricted to one connection.
	connect := func() *sqlx.DB {
		db, err := sqlx.Connect("mysql", dsn)
		require.NoError(t, err)

		t.Cleanup(func() {
			db.Close()
		})

		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(0)

		var database string
		require.NoError(t,
			db.Get(&database, "SELECT DATABASE()"))

		require.Equal(t, "reservation_test", database)

		var autocommit int
		require.NoError(t,
			db.Get(&autocommit, "SELECT @@autocommit"))

		require.Equal(t, 1, autocommit)

		_, err = db.Exec(
			"SET SESSION innodb_lock_wait_timeout = 5",
		)
		require.NoError(t, err)

		return db
	}

	dbA := connect()
	dbB := connect()
	dbC := connect()

	// Verify three independent MySQL connections.
	connectionIDs := make(map[int64]bool)

	for _, db := range []*sqlx.DB{dbA, dbB, dbC} {
		var id int64

		require.NoError(t,
			db.Get(&id, "SELECT CONNECTION_ID()"))

		require.False(t, connectionIDs[id])
		connectionIDs[id] = true
	}

	require.Len(t, connectionIDs, 3)

	t.Log("Phase 1: three independent MySQL connections verified")

	var lockMode int

	require.NoError(t, dbC.Get(
		&lockMode,
		"SELECT @@innodb_autoinc_lock_mode",
	))

	require.Equal(t, 2, lockMode)

	// Never overwrite an existing signaling table.
	var existingTables int

	require.NoError(t, dbC.Get(
		&existingTables,
		`SELECT COUNT(*)
         FROM information_schema.tables
         WHERE table_schema = DATABASE()
           AND table_name = 'signaling'`,
	))

	require.Zero(t, existingTables)

	// Shared table required for cross-connection visibility.
	// Deliberately omit production foreign keys.
	_, err := dbC.Exec(`
        CREATE TABLE signaling (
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

	// Register cleanup only after successful creation.
	t.Cleanup(func() {
		_, err := dbC.Exec("DROP TABLE signaling")

		if err != nil {
			t.Errorf("test table cleanup failed: %v", err)
		}
	})

	// Writer A: allocate an ID without committing.
	txA, err := dbA.Beginx()
	require.NoError(t, err)

	defer txA.Rollback()

	resultA, err := txA.Exec(`
        INSERT INTO signaling
            (token, game_id, player_id, data)
        VALUES (?, ?, ?, ?)
    `, "AAA", int64(65), int64(101), "candidate-A")

	require.NoError(t, err)

	idA, err := resultA.LastInsertId()
	require.NoError(t, err)
	require.Equal(t, int64(1), idA)

	t.Logf(
		"Phase 2: candidate A allocated ID %d, uncommitted",
		idA,
	)

	// Writer B: actual production repository Save().
	writerRepo := &SignalingRepositoryMySqlImpl{
		DB: dbB,
	}

	savedB, err := writerRepo.Save(&models.Signaling{
		GameId:   65,
		PlayerId: 101,
		Token:    "AAA",
		Data:     "candidate-B",
	})

	require.NoError(t, err)
	require.NotNil(t, savedB)
	require.Equal(t, int64(2), savedB.Id)

	t.Logf(
		"Phase 3: candidate B committed with ID %d",
		savedB.Id,
	)

	// Poller: actual production FindByPeer().
	pollerRepo := &SignalingRepositoryMySqlImpl{
		DB: dbC,
	}

	firstPoll, err := pollerRepo.FindByPeer(
		65, 101, "AAA", 0,
	)

	require.NoError(t, err)
	require.Len(t, firstPoll, 1)
	require.Equal(t, savedB.Id, firstPoll[0].Id)
	require.Equal(t, "candidate-B", firstPoll[0].Data)

	cursor := firstPoll[0].Id

	t.Logf(
		"Phase 4: first poll observed only ID %d; cursor=%d",
		firstPoll[0].Id, cursor,
	)

	// Make the earlier ID visible after cursor advancement.
	require.NoError(t, txA.Commit())

	t.Logf(
		"Phase 5: candidate A committed with earlier ID %d",
		idA,
	)

	secondPoll, err := pollerRepo.FindByPeer(
		65, 101, "AAA", cursor,
	)

	require.NoError(t, err)
	require.NotNil(t, secondPoll)
	require.Empty(t, secondPoll)

	t.Log(
		"Phase 6: incremental poll returned no candidates",
	)

	// Establish committed database ground truth.
	allRows, err := pollerRepo.FindByPeer(
		65, 101, "AAA", 0,
	)

	require.NoError(t, err)
	require.Len(t, allRows, 2)

	require.Equal(t, idA, allRows[0].Id)
	require.Equal(t, "candidate-A", allRows[0].Data)

	require.Equal(t, savedB.Id, allRows[1].Id)
	require.Equal(t, "candidate-B", allRows[1].Data)

	t.Log(
		"Phase 7: ground truth contains both committed candidates",
	)

	t.Logf(
		"DIAGNOSTIC: candidate ID %d became visible behind cursor %d",
		idA, cursor,
	)

	t.Log(
		"Out-of-order commit candidate-loss mechanism reproduced",
	)
}
