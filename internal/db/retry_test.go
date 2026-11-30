package db

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

type testSQLiteCode int

func (c testSQLiteCode) Error() string { return fmt.Sprintf("sqlite code %d", c) }
func (c testSQLiteCode) Code() int     { return int(c) }

func TestRetryBusy(t *testing.T) {
	for _, code := range []int{5, 517, 261} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			calls := 0
			err := RetryBusy(context.Background(), func(context.Context) error {
				calls++
				if calls == 1 {
					return fmt.Errorf("wrapped: %w", testSQLiteCode(code))
				}
				return nil
			})
			if err != nil || calls != 2 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
	t.Run("nonbusy", func(t *testing.T) {
		calls := 0
		err := RetryBusy(context.Background(), func(context.Context) error {
			calls++
			return testSQLiteCode(19)
		})
		if calls != 1 || err == nil {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
	t.Run("bounded", func(t *testing.T) {
		calls := 0
		err := RetryBusy(context.Background(), func(context.Context) error {
			calls++
			return testSQLiteCode(517)
		})
		if calls != 4 || !IsBusy(err) {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := 0
		err := RetryBusy(ctx, func(context.Context) error {
			calls++
			cancel()
			return testSQLiteCode(5)
		})
		if calls != 1 || !errors.Is(err, context.Canceled) {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}

// Force a real WAL snapshot conflict: a read transaction observes old data,
// another connection commits, then the first transaction tries to write.
// The retry must start a fresh transaction instead of replaying a stale one.
func TestRetryBusySnapshot(t *testing.T) {
	conn, err := Open(filepath.Join(t.TempDir(), "retry.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err = conn.ExecContext(ctx, "CREATE TABLE retry_values (value INTEGER NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.ExecContext(ctx, "INSERT INTO retry_values VALUES (0)"); err != nil {
		t.Fatal(err)
	}
	calls := 0
	var firstErr error
	err = RetryBusy(ctx, func(ctx context.Context) error {
		calls++
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var value int
		if err = tx.QueryRowContext(ctx, "SELECT value FROM retry_values").Scan(&value); err != nil {
			return err
		}
		if calls == 1 {
			if _, err = conn.ExecContext(ctx, "UPDATE retry_values SET value=10"); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, "UPDATE retry_values SET value=?", value+1); err != nil {
			if calls == 1 {
				firstErr = err
			}
			return err
		}
		return tx.Commit()
	})
	if err != nil {
		t.Fatal(err)
	}
	var coded interface{ Code() int }
	if calls != 2 || !errors.As(firstErr, &coded) || coded.Code() != 517 {
		t.Fatalf("expected one BUSY_SNAPSHOT retry, calls=%d err=%v", calls, firstErr)
	}
	var value int
	if err := conn.QueryRowContext(ctx, "SELECT value FROM retry_values").Scan(&value); err != nil || value != 11 {
		t.Fatalf("value=%d err=%v", value, err)
	}
}
