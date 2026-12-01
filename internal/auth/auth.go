package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/fonu/fonu/internal/validate"
)

const sessionTTL = 7 * 24 * time.Hour

var ErrUnauthorized = errors.New("unauthorized")
var ErrNotInitialized = errors.New("not initialized")

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) IsInitialized(ctx context.Context) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM admins`).Scan(&count)
	return count > 0, err
}

type installAdminFile struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Service) ApplyInstallAdmin(ctx context.Context, bootstrapPath string, log *slog.Logger) error {
	if bootstrapPath != "" {
		raw, err := os.ReadFile(bootstrapPath)
		if err == nil {
			defer func() { _ = os.Remove(bootstrapPath) }()
			var boot installAdminFile
			if err := json.Unmarshal(raw, &boot); err != nil {
				return fmt.Errorf("read install admin: %w", err)
			}
			if err := s.upsertAdmin(ctx, strings.TrimSpace(boot.Username), boot.Password, log); err != nil {
				return err
			}
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return s.EnsureDefaultAdmin(ctx, log)
}

func (s *Service) EnsureDefaultAdmin(ctx context.Context, log *slog.Logger) error {
	initialized, err := s.IsInitialized(ctx)
	if err != nil {
		return err
	}
	if initialized {
		return nil
	}
	username := strings.TrimSpace(os.Getenv("FONU_ADMIN_USERNAME"))
	password := os.Getenv("FONU_ADMIN_PASSWORD")
	if username == "" || password == "" {
		return nil
	}
	return s.upsertAdmin(ctx, username, password, log)
}

func (s *Service) upsertAdmin(ctx context.Context, username, password string, log *slog.Logger) error {
	if username == "" || password == "" {
		return nil
	}
	initialized, err := s.IsInitialized(ctx)
	if err != nil {
		return err
	}
	if !initialized {
		if err := s.Setup(ctx, username, password); err != nil {
			return err
		}
		log.Info("已使用安装时设置的管理员账号", "module", "SYSTEM", "username", username)
		return nil
	}
	if err := validate.Username(username); err != nil {
		return err
	}
	if err := validate.Password(password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var adminID int
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM admins ORDER BY id LIMIT 1`).Scan(&adminID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE admins SET username = ?, password_hash = ? WHERE id = ?`, username, string(hash), adminID); err != nil { return err }
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ?`, adminID); err != nil { return err }
	if err := tx.Commit(); err != nil { return err }
	log.Info("已按安装向导更新管理员账号", "module", "SYSTEM", "username", username)
	return nil
}

func (s *Service) Setup(ctx context.Context, username, password string) error {
	if err := validate.Username(username); err != nil {
		return err
	}
	if err := validate.Password(password); err != nil {
		return err
	}

	initialized, err := s.IsInitialized(ctx)
	if err != nil {
		return err
	}
	if initialized {
		return fmt.Errorf("管理员已初始化")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	result, err := s.db.ExecContext(ctx, `INSERT INTO admins(username, password_hash) SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM admins)`, username, string(hash))
	if err != nil { return err }
	n, err := result.RowsAffected()
	if err != nil { return err }
	if n != 1 { return fmt.Errorf("管理员已初始化") }
	return nil
}

func (s *Service) Login(ctx context.Context, username, password string) (string, error) {
	var adminID int
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT id, password_hash FROM admins WHERE username = ?`, username).Scan(&adminID, &hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrUnauthorized
		}
		return "", err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return "", ErrUnauthorized
	}
	return s.createSession(ctx, adminID, hash)
}

func (s *Service) AdminIDForSession(ctx context.Context, sessionID string) (int, error) {
	if sessionID == "" {
		return 0, ErrUnauthorized
	}
	var adminID int
	err := s.db.QueryRowContext(ctx, `SELECT admin_id FROM sessions WHERE id = ? AND expires_at > ?`, sessionDigest(sessionID), time.Now().UTC().Format(time.RFC3339)).Scan(&adminID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrUnauthorized
		}
		return 0, err
	}
	return adminID, nil
}

func (s *Service) ChangePassword(ctx context.Context, adminID int, oldPassword, newPassword string) error {
	if err := validate.Password(newPassword); err != nil {
		return err
	}
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM admins WHERE id = ?`, adminID).Scan(&hash)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(oldPassword)); err != nil {
		return fmt.Errorf("当前密码不正确")
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE admins SET password_hash = ? WHERE id = ? AND password_hash = ?`, string(newHash), adminID, hash)
	if err != nil { return err }
	n, err := result.RowsAffected()
	if err != nil { return err }
	if n != 1 { return ErrUnauthorized }
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ?`, adminID); err != nil { return err }
	return tx.Commit()
}

func (s *Service) Username(ctx context.Context, adminID int) (string, error) {
	var username string
	err := s.db.QueryRowContext(ctx, `SELECT username FROM admins WHERE id = ?`, adminID).Scan(&username)
	return username, err
}

func (s *Service) ChangeUsername(ctx context.Context, adminID int, password, newUsername string) error {
	newUsername = strings.TrimSpace(newUsername)
	if err := validate.Username(newUsername); err != nil {
		return err
	}
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM admins WHERE id = ?`, adminID).Scan(&hash)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return fmt.Errorf("当前密码不正确")
	}
	current, err := s.Username(ctx, adminID)
	if err != nil {
		return err
	}
	if current == newUsername {
		return nil
	}
	result, err := s.db.ExecContext(ctx, `UPDATE admins SET username = ? WHERE id = ? AND password_hash = ?`, newUsername, adminID, hash)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return fmt.Errorf("用户名已被使用")
		}
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrUnauthorized
	}
	return nil
}

// UpdateAccount applies optional credential changes in one transaction.
// Empty new fields retain the existing values. Verify the current password
// once, and guard against concurrent credential changes before committing.
func (s *Service) UpdateAccount(ctx context.Context, adminID int, password, newUsername, newPassword string) (string, bool, error) {
 newUsername = strings.TrimSpace(newUsername)
 if newUsername != "" {
  if err := validate.Username(newUsername); err != nil { return "", false, err }
 }
 if newPassword != "" {
  if err := validate.Password(newPassword); err != nil { return "", false, err }
 }
 var current, hash string
 if err := s.db.QueryRowContext(ctx, "SELECT username, password_hash FROM admins WHERE id = ?", adminID).Scan(&current, &hash); err != nil { return "", false, err }
 if newUsername == "" { newUsername = current }
 if newUsername == current && newPassword == "" { return current, false, nil }
 if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil { return "", false, fmt.Errorf("当前密码不正确") }
 newHash := hash
 if newPassword != "" {
  encoded, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
  if err != nil { return "", false, err }
  newHash = string(encoded)
 }
 tx, err := s.db.BeginTx(ctx, nil)
 if err != nil { return "", false, err }
 defer tx.Rollback()
 result, err := tx.ExecContext(ctx, "UPDATE admins SET username = ?, password_hash = ? WHERE id = ? AND username = ? AND password_hash = ?", newUsername, newHash, adminID, current, hash)
 if err != nil {
  if strings.Contains(err.Error(), "UNIQUE") { return "", false, fmt.Errorf("用户名已被使用") }
  return "", false, err
 }
 n, err := result.RowsAffected()
 if err != nil { return "", false, err }
 if n != 1 { return "", false, ErrUnauthorized }
 if newPassword != "" {
  if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE admin_id = ?", adminID); err != nil { return "", false, err }
 }
 if err := tx.Commit(); err != nil { return "", false, err }
 return newUsername, newPassword != "", nil
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionDigest(sessionID))
	return err
}

func (s *Service) ValidateSession(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return ErrUnauthorized
	}
	var expiresAt string
	err := s.db.QueryRowContext(ctx, `SELECT expires_at FROM sessions WHERE id = ?`, sessionDigest(sessionID)).Scan(&expiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnauthorized
		}
		return err
	}
	expires, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return ErrUnauthorized
	}
	if time.Now().After(expires) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionDigest(sessionID))
		return ErrUnauthorized
	}
	return nil
}

func (s *Service) createSession(ctx context.Context, adminID int, verifiedHash string) (string, error) {
	id, err := randomToken(32)
	if err != nil {
		return "", err
	}
	expires := time.Now().Add(sessionTTL).UTC().Format(time.RFC3339)
	result, err := s.db.ExecContext(ctx, `INSERT INTO sessions(id, admin_id, expires_at) SELECT ?, id, ? FROM admins WHERE id = ? AND password_hash = ?`, sessionDigest(id), expires, adminID, verifiedHash)
	if err != nil { return "", err }
	n, err := result.RowsAffected()
	if err != nil { return "", err }
	if n != 1 { return "", ErrUnauthorized }
	return id, nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}


// The prefix distinguishes digests from legacy plaintext tokens in restored databases.
func sessionDigest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return "sha256:" + hex.EncodeToString(digest[:])
}

func (s *Service) CleanupSessions(ctx context.Context) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, time.Now().UTC().Format(time.RFC3339)); err != nil && ctx.Err() == nil {
		slog.Warn("session cleanup failed", "error", err)
	}
}
