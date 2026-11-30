package db

import (
	"context"
	"errors"
	"time"
)

// IsBusy recognizes SQLite primary and extended SQLITE_BUSY errors, including
// BUSY_SNAPSHOT (517). Do not retry constraint, I/O or corruption errors.
func IsBusy(err error) bool {
	var coded interface{ Code() int }
	return errors.As(err, &coded) && coded.Code()&0xff == 5
}

// RetryBusy is only for repeatable local statements or whole transactions.
// A transaction callback must roll back on failure and begin a fresh
// transaction on each attempt. Never wrap network calls or external effects.
// The caller supplies a deadline covering both driver busy_timeout and backoff.
func RetryBusy(ctx context.Context, fn func(context.Context) error) error {
	const attempts = 4
	delay := 75 * time.Millisecond
	for i := 0; ; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := fn(ctx)
		if err == nil || !IsBusy(err) || i+1 == attempts {
			return err
		}
		if ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.Join(err, ctx.Err())
		case <-timer.C:
		}
		delay *= 2
	}
}
