package secret

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

 "github.com/fonu/fonu/internal/credentialstore"
)

const rotationFile = ".secret_key.next"

func HasPendingRotation(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, rotationFile))
	return !os.IsNotExist(err)
}

// A durable pending key is written before touching the database. Every value
// is accepted under either key, making a restart after commit safe.
func RotateLegacyKey(ctx context.Context, db *sql.DB, dir, current string) (string, error) {
	path := filepath.Join(dir, rotationFile)
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if current != LegacyDefaultKey { return current, nil }
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil { return "", err }
		raw = []byte(base64.RawStdEncoding.EncodeToString(b))
		if err := writeKeyFile(dir, rotationFile, string(raw)); err != nil { return "", err }
	} else if err != nil { return "", err }
	next := string(raw)
	if next == LegacyDefaultKey { return "", fmt.Errorf("invalid rotation key") }
	if err := ValidateStoredKey(next); err != nil { return "", err }
	if current != LegacyDefaultKey && current != next { return "", fmt.Errorf("pending key rotation conflicts with configured key") }
	oldBox, err := NewBox(LegacyDefaultKey)
	if err != nil { return "", err }
	newBox, err := NewBox(next)
	if err != nil { return "", err }
	convert := func(value string) (string, error) {
		if value == "" { return "", nil }
		if _, err := newBox.Decrypt(value); err == nil { return value, nil }
		plain, err := oldBox.Decrypt(value)
		if err != nil { return "", err }
		return newBox.Encrypt(plain)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil { return "", err }
	defer tx.Rollback()
 entries,err:=credentialstore.Scan(ctx,tx)
 if err!=nil{return "",err}
 for _,entry:=range entries{
  updated,err:=convert(entry.Value)
  if err!=nil{return "",fmt.Errorf("rotate %s: %w",entry.Label,err)}
  if updated!=entry.Value{if err:=entry.Replace(ctx,tx,updated);err!=nil{return "",err}}
 }
	if err := tx.Commit(); err != nil { return "", err }
	if err := SaveStoredKey(dir, next); err != nil { return "", err }
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) { return "", err }
	return next, nil
}
