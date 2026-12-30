// Command taosu-sync serves private per-tenant SQLite databases.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"

	"taosu/core/protocol"
)

type server struct {
	dir      string
	registry *sql.DB
}

func openDB(path, schema string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=5000;" + schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func newServer(dir string) (*server, error) {
	if err := os.MkdirAll(filepath.Join(dir, "tenants"), 0700); err != nil {
		return nil, err
	}
	db, err := openDB(filepath.Join(dir, "tenants.db"), `
	CREATE TABLE IF NOT EXISTS tenants(id TEXT PRIMARY KEY,name TEXT UNIQUE NOT NULL);
	CREATE TABLE IF NOT EXISTS tokens(hash BLOB PRIMARY KEY,tenant TEXT NOT NULL,label TEXT NOT NULL,UNIQUE(tenant,label));`)
	return &server{dir, db}, err
}

func (s *server) manage(args []string) (string, error) {
	if len(args) == 2 && args[0] == "create" {
		id := rand.Text()
		_, err := s.registry.Exec("INSERT INTO tenants VALUES(?,?)", id, args[1])
		return id, err
	}
	if len(args) != 3 {
		return "", errors.New("usage: create TENANT | token TENANT LABEL | revoke TENANT LABEL | serve")
	}
	var id string
	if err := s.registry.QueryRow("SELECT id FROM tenants WHERE name=?", args[1]).Scan(&id); err != nil {
		return "", err
	}
	switch args[0] {
	case "token":
		token := id + "." + rand.Text() + rand.Text()
		hash := sha256.Sum256([]byte(token))
		_, err := s.registry.Exec("INSERT INTO tokens VALUES(?,?,?)", hash[:], id, args[2])
		return token, err
	case "revoke":
		res, err := s.registry.Exec("DELETE FROM tokens WHERE tenant=? AND label=?", id, args[2])
		if err != nil {
			return "", err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return "", errors.New("unknown token")
		}
		return "revoked", nil
	default:
		return "", errors.New("unknown command")
	}
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.URL.Path != "/api/v1/sync" {
		http.NotFound(w, r)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	hash := sha256.Sum256([]byte(token))
	var id string
	if !ok || s.registry.QueryRowContext(r.Context(), "SELECT tenant FROM tokens WHERE hash=?", hash[:]).Scan(&id) != nil {
		http.Error(w, "unauthorized", 401)
		return
	}
	var req protocol.SyncRequest
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<20))
	if err != nil || json.Unmarshal(body, &req) != nil || req.Batch == "" || len(req.Batch) > 128 || !req.Valid() {
		http.Error(w, "invalid batch", 400)
		return
	}
	out, err := s.exchange(r.Context(), id, req)
	if errors.Is(err, errConflict) {
		http.Error(w, "version or batch conflict", 409)
		return
	}
	if err != nil {
		log.Print(err)
		http.Error(w, "storage error", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(out)
}

func main() {
	dir := flag.String("data", "data", "storage directory")
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
	flag.Parse()
	s, err := newServer(*dir)
	if err != nil {
		log.Fatal(err)
	}
	defer s.registry.Close()
	if flag.NArg() == 1 && flag.Arg(0) == "serve" {
		srv := http.Server{Addr: *addr, Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: time.Minute}
		log.Fatal(srv.ListenAndServe())
	}
	result, err := s.manage(flag.Args())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result)
}

var errConflict = errors.New("conflicting sync state")

const schema = `
CREATE TABLE IF NOT EXISTS batches(id TEXT PRIMARY KEY,digest TEXT NOT NULL,version INTEGER UNIQUE);
CREATE TABLE IF NOT EXISTS counts(word TEXT PRIMARY KEY,n INTEGER NOT NULL,version INTEGER NOT NULL) STRICT;
CREATE TABLE IF NOT EXISTS rules(word TEXT,code TEXT,excluded INTEGER,version INTEGER,PRIMARY KEY(word,code));
CREATE INDEX IF NOT EXISTS counts_version ON counts(version);
CREATE INDEX IF NOT EXISTS rules_version ON rules(version);`

func (s *server) exchange(ctx context.Context, id string, req protocol.SyncRequest) (protocol.SyncChanges, error) {
	var out protocol.SyncChanges
	db, err := openDB(filepath.Join(s.dir, "tenants", id+".db"), schema)
	if err != nil {
		return out, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = tx.QueryRow("SELECT coalesce(max(version),0) FROM batches").Scan(&out.Version); err != nil {
		return out, err
	}
	if req.Version > out.Version {
		return out, errConflict
	}
	if len(req.Frequencies)+len(req.Exclusions) > 0 {
		raw, _ := json.Marshal(req)
		sum := sha256.Sum256(raw)
		digest := hex.EncodeToString(sum[:])
		var old string
		err = tx.QueryRow("SELECT digest FROM batches WHERE id=?", req.Batch).Scan(&old)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			out.Version++
			if _, err = tx.Exec("INSERT INTO batches VALUES(?,?,?)", req.Batch, digest, out.Version); err != nil {
				return out, err
			}
			for w, n := range req.Frequencies {
				if _, err = tx.Exec(`INSERT INTO counts VALUES(?,?,?) ON CONFLICT(word) DO UPDATE SET n=n+excluded.n,version=excluded.version`, w, n, out.Version); err != nil {
					return out, err
				}
			}
			for _, r := range req.Exclusions {
				if _, err = tx.Exec(`INSERT INTO rules VALUES(?,?,?,?) ON CONFLICT(word,code) DO UPDATE SET excluded=excluded.excluded,version=excluded.version WHERE rules.version=?`, r.Word, r.Code, r.Excluded, out.Version, r.Version); err != nil {
					return out, err
				}
			}
		case err != nil:
			return out, err
		case old != digest:
			return out, errConflict
		}
	}
	out.Frequencies = map[string]uint64{}
	rows, err := tx.Query("SELECT word,n FROM counts WHERE version>?", req.Version)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var w string
		var n uint64
		if err = rows.Scan(&w, &n); err != nil {
			return out, err
		}
		out.Frequencies[w] = n
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows, err = tx.Query("SELECT word,code,excluded,version FROM rules WHERE version>?", req.Version)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r protocol.SyncRule
		if err = rows.Scan(&r.Word, &r.Code, &r.Excluded, &r.Version); err != nil {
			return out, err
		}
		out.Exclusions = append(out.Exclusions, r)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
