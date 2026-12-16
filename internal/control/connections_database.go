package control

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
)

// There is no free-form SQL interface. Inspect reads the column catalogue of
// one schema. Delivery inserts one bounded row in a pre-provisioned table
// whose primary key is the delivery ID. No DDL, upsert or data modifications.
func databaseConnection(ctx context.Context, dial pinnedConnection, in connectionInput, out *connectionDelivery) ([]string, error) {
	var db *sql.DB
	host := net.JoinHostPort(in.Host, strconv.Itoa(in.Port))
	query := "SELECT table_name,column_name,data_type FROM information_schema.columns WHERE table_schema=$1 ORDER BY table_name,ordinal_position LIMIT 20"
	insert := "INSERT INTO " + pq.QuoteIdentifier(in.Scope) + ".collaboration_deliveries (delivery_id,content) VALUES ($1,$2)"
	if in.Kind == "postgres" {
		target := url.URL{Scheme: "postgres", User: url.UserPassword(in.Username, in.Secret), Host: host, Path: "/" + in.Database}
		options := url.Values{"connect_timeout": {"3"}, "sslmode": {"verify-full"}, "statement_timeout": {"4000"}, "lock_timeout": {"1000"}, "application_name": {"collaboration_library"}}
		if file := os.Getenv("AGENTTEAM_CONNECTION_CA_FILE"); file != "" {
			options.Set("sslrootcert", file)
		}
		if out == nil {
			options.Set("default_transaction_read_only", "on")
		}
		target.RawQuery = options.Encode()
		conn, err := pq.NewConnector(target.String())
		if err != nil {
			return nil, errConnection
		}
		conn.Dialer(dial)
		db = sql.OpenDB(conn)
	} else {
		cfg := mysql.NewConfig()
		cfg.User, cfg.Passwd, cfg.Net, cfg.Addr, cfg.DBName = in.Username, in.Secret, "tcp", host, in.Database
		tlsConfig, err := connectionTLS(in.Host)
		if err != nil {
			return nil, err
		}
		cfg.TLS = tlsConfig
		cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 3*time.Second, 4*time.Second, 3*time.Second
		cfg.DialFunc = dial.DialContext
		cfg.Logger = log.New(io.Discard, "", 0)
		cfg.MaxAllowedPacket = 64 * 1024
		cfg.Params = map[string]string{"innodb_lock_wait_timeout": "1", "lock_wait_timeout": "1"}
		conn, err := mysql.NewConnector(cfg)
		if err != nil {
			return nil, errConnection
		}
		db = sql.OpenDB(conn)
		query = "SELECT /*+ MAX_EXECUTION_TIME(4000) */ table_name,column_name,data_type FROM information_schema.columns WHERE table_schema=? ORDER BY table_name,ordinal_position LIMIT 20"
		insert = "INSERT LOW_PRIORITY INTO collaboration_deliveries (delivery_id,content) VALUES (?,?)"
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// Reserve one connection rather than allowing database/sql to replay a
	// failed write on a new connection.
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, errConnection
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: out == nil})
	if err != nil {
		return nil, errConnection
	}
	defer tx.Rollback()
	if out != nil {
		if _, err := tx.ExecContext(ctx, insert, out.Key, out.Text); err != nil {
			return nil, errConnection
		}
		if tx.Commit() != nil {
			return nil, errConnection
		}
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, query, in.Scope)
	if err != nil {
		return nil, errConnection
	}
	defer rows.Close()
	var result []string
	for len(result) < connectionRowLimit && rows.Next() {
		var table, column, kind string
		if rows.Scan(&table, &column, &kind) != nil {
			return nil, errConnection
		}
		result = append(result, fmt.Sprintf("%s.%s (%s)", table, column, kind))
	}
	if rows.Err() != nil {
		return nil, errConnection
	}
	return result, nil
}
