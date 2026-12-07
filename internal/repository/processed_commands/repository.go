package processed_commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
	txManager "github.com/adeladnagulov/TripGo/internal/infra/postgres/transaction"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

func NewRepository(pool *pgxpool.Pool, queryTimeout time.Duration) *Repository {
	return &Repository{
		pool:         pool,
		queryTimeout: queryTimeout,
	}
}

type dbExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func getDbExecutor(ctx context.Context, pool *pgxpool.Pool) dbExecutor {
	if tx, ok := ctx.Value(txManager.TxKey).(pgx.Tx); ok {
		return tx
	}
	return pool
}

func (r *Repository) Exists(ctx context.Context, commandID uuid.UUID) (bool, error) {
	queryCtx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	dbExc := getDbExecutor(queryCtx, r.pool)

	query, args, err := squirrel.Select("1").
		From("processed_commands").
		Where(squirrel.Eq{"command_id": commandID}).
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build exists query: %w", err)
	}

	var exists int
	err = dbExc.QueryRow(queryCtx, query, args...).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("failed to check processed_commands existence: %w", err)
	}

	return true, nil
}

func (r *Repository) Insert(ctx context.Context, commandID uuid.UUID, tripID uuid.UUID) (bool, error) {
	queryCtx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	dbExc := getDbExecutor(queryCtx, r.pool)

	query, args, err := squirrel.Insert("processed_commands").
		Columns("command_id", "trip_id").
		Values(commandID, tripID).
		Suffix("ON CONFLICT (command_id) DO NOTHING").
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build insert query: %w", err)
	}

	tag, err := dbExc.Exec(queryCtx, query, args...)
	if err != nil {
		return false, fmt.Errorf("failed to insert into processed_commands: %w", err)
	}

	return tag.RowsAffected() == 1, nil
}
