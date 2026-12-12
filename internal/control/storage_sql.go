package control

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"
)

type DatabaseConfig struct {
	Type string `json:"type"`
	DSN  string `json:"dsn,omitempty"`
}

type recordKey struct{ collection, id string }
type recordStore struct {
	db                        *sql.DB
	driver, id, owner, source string
	revision                  int64
	known                     map[recordKey][32]byte
}

func connectRecords(root string, cfg DatabaseConfig, readonly bool) (*recordStore, error) {
	driver, dsn := cfg.Type, cfg.DSN
	if driver == "" {
		driver = "sqlite"
	}
	switch driver {
	case "sqlite":
		if dsn != "" {
			return nil, errors.New("sqlite uses state.sqlite3 in the data directory")
		}
		path, err := filepath.Abs(filepath.Join(root, "state.sqlite3"))
		if err != nil {
			return nil, err
		}
		name := filepath.ToSlash(path)
		if !strings.HasPrefix(name, "/") {
			name = "/" + name
		}
		u := url.URL{Scheme: "file", Path: name}
		q := u.Query()
		q.Add("_pragma", "busy_timeout(5000)")
		if readonly {
			q.Set("mode", "ro")
		} else {
			q.Add("_pragma", "journal_mode(WAL)")
			q.Add("_pragma", "synchronous(FULL)")
		}
		u.RawQuery = q.Encode()
		dsn = u.String()
	case "postgres":
		if dsn == "" {
			return nil, errors.New("postgres requires a database DSN")
		}
	default:
		return nil, errors.New("database type must be sqlite or postgres")
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, errors.New("invalid database configuration")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("cannot connect to configured " + driver + " database")
	}
	return &recordStore{db: db, driver: driver, known: make(map[recordKey][32]byte)}, nil
}

// Each row is independently addressable. A transaction advances the generation
// with its edits, so a stale process cannot overwrite newer durable state.
func (b *recordStore) initialize(owner string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		"CREATE TABLE IF NOT EXISTS app_store_v1 (slot INTEGER PRIMARY KEY, instance_id TEXT NOT NULL, owner_hash TEXT NOT NULL, revision BIGINT NOT NULL, imported_from TEXT NOT NULL)",
		"CREATE TABLE IF NOT EXISTS app_records_v1 (collection TEXT NOT NULL, record_id TEXT NOT NULL, payload TEXT NOT NULL, PRIMARY KEY(collection,record_id))",
	} {
		if _, err = tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO app_store_v1(slot,instance_id,owner_hash,revision,imported_from) VALUES(1,$1,$2,0,'') ON CONFLICT(slot) DO NOTHING", uuid(), owner)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func keyedID(key string) string { return base64.RawURLEncoding.EncodeToString([]byte(key)) }

func (b *recordStore) load(owner string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// Reading the metadata on both sides of the row scan also detects a
	// concurrent commit at PostgreSQL's default READ COMMITTED isolation level.
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT instance_id,owner_hash,revision,imported_from FROM app_store_v1 WHERE slot=1").Scan(&b.id, &b.owner, &b.revision, &b.source); err != nil {
		return nil, err
	}
	if b.owner != owner {
		return nil, errors.New("database belongs to a different data directory or application")
	}
	if b.revision == 0 {
		return nil, nil
	}
	state := map[string]any{"version": 1, "devices": map[string]any{}, "threads": map[string]any{}, "requests": map[string]any{}}
	rows, err := tx.QueryContext(ctx, "SELECT collection, record_id, payload FROM app_records_v1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key recordKey
		var payload []byte
		if err = rows.Scan(&key.collection, &key.id, &payload); err != nil {
			return nil, err
		}
		id, err := base64.RawURLEncoding.DecodeString(key.id)
		if err != nil {
			return nil, err
		}
		group, ok := state[key.collection].(map[string]any)
		if !ok {
			group = map[string]any{}
			state[key.collection] = group
		}
		group[string(id)] = json.RawMessage(payload)
		b.known[key] = sha256.Sum256(payload)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	var revision int64
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM app_store_v1 WHERE slot=1").Scan(&revision); err != nil {
		return nil, err
	}
	if revision != b.revision {
		return nil, errors.New("database changed during startup; retry")
	}
	return json.Marshal(state)
}

func (b *recordStore) save(state diskState) error {
	next := make(map[recordKey][32]byte, len(b.known))
	changes := map[recordKey][]byte{}
	fields := reflect.ValueOf(state)
	for i := 0; i < fields.NumField(); i++ {
		records := fields.Field(i)
		if records.Kind() != reflect.Map {
			continue
		}
		collection, _, _ := strings.Cut(fields.Type().Field(i).Tag.Get("json"), ",")
		it := records.MapRange()
		for it.Next() {
			key := recordKey{collection, keyedID(it.Key().String())}
			payload, err := json.Marshal(it.Value().Interface())
			if err != nil {
				return err
			}
			sum := sha256.Sum256(payload)
			next[key] = sum
			if old, ok := b.known[key]; !ok || old != sum {
				changes[key] = payload
			}
		}
	}
	if b.revision > 0 && len(changes) == 0 && len(next) == len(b.known) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE app_store_v1 SET revision=revision+1,imported_from=$1 WHERE slot=1 AND instance_id=$2 AND revision=$3", b.source, b.id, b.revision)
	if err != nil {
		return err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("database was updated by another process; restart with one writer")
	}
	for k, payload := range changes {
		_, err = tx.ExecContext(ctx, "INSERT INTO app_records_v1(collection,record_id,payload) VALUES($1,$2,$3) ON CONFLICT(collection,record_id) DO UPDATE SET payload=excluded.payload", k.collection, k.id, string(payload))
		if err != nil {
			return err
		}
	}
	for k := range b.known {
		if _, ok := next[k]; !ok {
			if _, err = tx.ExecContext(ctx, "DELETE FROM app_records_v1 WHERE collection=$1 AND record_id=$2", k.collection, k.id); err != nil {
				return err
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	b.known = next
	b.revision++
	return nil
}

func (s *Store) loadRecords(cfg DatabaseConfig) ([]byte, error) {
	marker, err := os.ReadFile(filepath.Join(s.root, "storage.id"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	b, err := connectRecords(s.root, cfg, false)
	if err != nil {
		return nil, err
	}
	s.records = b
	owner := s.Group("AgentTeam database v1")
	if err = b.initialize(owner); err != nil {
		return nil, err
	}
	raw, err := b.load(owner)
	if err != nil {
		return nil, err
	}
	if len(marker) > 0 && string(marker) != b.driver+":"+b.id {
		if b.driver != "postgres" || !strings.HasPrefix(string(marker), "sqlite:") {
			return nil, errors.New("database differs from storage.id; restore the matching database and data directory")
		}
		local, err := connectRecords(s.root, DatabaseConfig{}, true)
		if err != nil {
			return nil, err
		}
		defer local.db.Close()
		source, err := local.load(owner)
		if err != nil {
			return nil, err
		}
		stamp := fmt.Sprintf("%s:%d", local.id, local.revision)
		if "sqlite:"+local.id != string(marker) || local.revision == 0 || b.revision > 0 && b.source != stamp {
			return nil, errors.New("external database does not match the SQLite migration source")
		}
		if b.revision == 0 {
			b.source = stamp
			raw = source
		}
	}
	if raw == nil {
		raw, err = os.ReadFile(filepath.Join(s.root, "state.json"))
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return raw, nil
}

func (s *Store) markDatabase() error {
	path := filepath.Join(s.root, "storage.id")
	value := s.records.driver + ":" + s.records.id
	if old, err := os.ReadFile(path); err == nil && string(old) == value {
		return nil
	}
	if err := os.WriteFile(path+".tmp", []byte(value), 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
