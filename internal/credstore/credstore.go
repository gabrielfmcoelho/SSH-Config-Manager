package credstore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	_ "modernc.org/sqlite"
)

// Store provides encrypted credential storage backed by SQLite.
type Store struct {
	db   *sql.DB
	aead cipher.AEAD
}

// Open initialises the credential store in configDir (e.g. ~/.config/sshcm).
// It creates the directory, loads or generates the encryption key, and opens the database.
func Open(configDir string) (*Store, error) {
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return nil, fmt.Errorf("credstore: create dir: %w", err)
	}

	key, err := loadOrCreateKey(filepath.Join(configDir, "secret.key"))
	if err != nil {
		return nil, fmt.Errorf("credstore: key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	dbPath := filepath.Join(configDir, "credentials.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("credstore: open db: %w", err)
	}

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS credentials (
		host       TEXT PRIMARY KEY,
		password   BLOB,
		nonce      BLOB,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("credstore: create table: %w", err)
	}

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS tags (
		host TEXT,
		tag  TEXT,
		PRIMARY KEY (host, tag)
	)`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("credstore: create tags table: %w", err)
	}

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS descriptions (
		host        TEXT PRIMARY KEY,
		description TEXT
	)`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("credstore: create descriptions table: %w", err)
	}

	return &Store{db: db, aead: aead}, nil
}

// SavePassword encrypts and stores a password for the given host.
func (s *Store) SavePassword(host, password string) error {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	ciphertext := s.aead.Seal(nil, nonce, []byte(password), nil)

	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO credentials (host, password, nonce, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP)`,
		host, ciphertext, nonce,
	)
	return err
}

// GetPassword retrieves and decrypts a stored password.
// Returns ("", nil) when no password is stored for the host.
func (s *Store) GetPassword(host string) (string, error) {
	var ciphertext, nonce []byte
	err := s.db.QueryRow(
		`SELECT password, nonce FROM credentials WHERE host = ?`, host,
	).Scan(&ciphertext, &nonce)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	plain, err := s.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("credstore: decrypt: %w", err)
	}
	return string(plain), nil
}

// HasPassword reports whether a password is stored for the host.
func (s *Store) HasPassword(host string) (bool, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM credentials WHERE host = ?`, host,
	).Scan(&n)
	return n > 0, err
}

// DeletePassword removes a stored password for the host.
func (s *Store) DeletePassword(host string) error {
	_, err := s.db.Exec(`DELETE FROM credentials WHERE host = ?`, host)
	return err
}

// SetTags replaces all tags for a host with the given set.
func (s *Store) SetTags(host string, tags []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM tags WHERE host = ?`, host); err != nil {
		return err
	}
	for _, tag := range tags {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO tags (host, tag) VALUES (?, ?)`, host, tag); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetTags returns sorted tags for a single host.
func (s *Store) GetTags(host string) ([]string, error) {
	rows, err := s.db.Query(`SELECT tag FROM tags WHERE host = ? ORDER BY tag`, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

// GetAllTags returns a map of host → sorted tags for all hosts.
func (s *Store) GetAllTags() (map[string][]string, error) {
	rows, err := s.db.Query(`SELECT host, tag FROM tags ORDER BY host, tag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	m := make(map[string][]string)
	for rows.Next() {
		var host, tag string
		if err := rows.Scan(&host, &tag); err != nil {
			return nil, err
		}
		m[host] = append(m[host], tag)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Tags are already sorted by the ORDER BY clause, but ensure determinism.
	for h := range m {
		sort.Strings(m[h])
	}
	return m, nil
}

// GetDistinctTags returns a sorted list of all unique tags across all hosts.
func (s *Store) GetDistinctTags() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT tag FROM tags ORDER BY tag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

// DeleteTags removes all tags for a host.
func (s *Store) DeleteTags(host string) error {
	_, err := s.db.Exec(`DELETE FROM tags WHERE host = ?`, host)
	return err
}

// SetDescription stores a description for a host.
func (s *Store) SetDescription(host, description string) error {
	if description == "" {
		_, err := s.db.Exec(`DELETE FROM descriptions WHERE host = ?`, host)
		return err
	}
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO descriptions (host, description) VALUES (?, ?)`,
		host, description,
	)
	return err
}

// GetDescription returns the description for a host.
func (s *Store) GetDescription(host string) (string, error) {
	var desc string
	err := s.db.QueryRow(`SELECT description FROM descriptions WHERE host = ?`, host).Scan(&desc)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return desc, err
}

// GetAllDescriptions returns a map of host → description for all hosts.
func (s *Store) GetAllDescriptions() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT host, description FROM descriptions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	m := make(map[string]string)
	for rows.Next() {
		var host, desc string
		if err := rows.Scan(&host, &desc); err != nil {
			return nil, err
		}
		m[host] = desc
	}
	return m, rows.Err()
}

// DeleteDescription removes the description for a host.
func (s *Store) DeleteDescription(host string) error {
	_, err := s.db.Exec(`DELETE FROM descriptions WHERE host = ?`, host)
	return err
}

// Close closes the underlying database.
func (s *Store) Close() error {
	return s.db.Close()
}

func loadOrCreateKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil && len(data) == 32 {
		return data, nil
	}

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0600); err != nil {
		return nil, err
	}
	return key, nil
}
