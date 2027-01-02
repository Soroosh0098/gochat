package app

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const healthSampleCount = 288 // 24 hours at 5-minute intervals
type requestMetrics struct {
	mu       sync.Mutex
	requests uint64
	errors   uint64
	micros   uint64
}
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.code == 0 {
		s.code = code
		s.ResponseWriter.WriteHeader(code)
	}
}
func (s *statusWriter) Write(p []byte) (int, error) {
	if s.code == 0 {
		s.code = 200
	}
	return s.ResponseWriter.Write(p)
}
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }
func (a *App) measureAPI(next http.Handler, w http.ResponseWriter, r *http.Request) {
	// Avoid wrapping websocket, assets or long-lived services. No user/path/IP
	// labels or payloads are retained; only aggregate request count and latency.
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		next.ServeHTTP(w, r)
		return
	}
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w}
	next.ServeHTTP(sw, r)
	a.metrics.mu.Lock()
	a.metrics.requests++
	a.metrics.micros += uint64(time.Since(start).Microseconds())
	if sw.code >= 500 {
		a.metrics.errors++
	}
	a.metrics.mu.Unlock()
}

type HealthSample struct {
	At            int64   `json:"at"`
	DatabaseBytes int64   `json:"databaseBytes"`
	WALBytes      int64   `json:"walBytes"`
	PayloadBytes  int64   `json:"payloadBytes"`
	FreeDiskBytes *uint64 `json:"freeDiskBytes"`
	HeapBytes     uint64  `json:"heapBytes"`
	Goroutines    int     `json:"goroutines"`
	Connections   int     `json:"connections"`
	Requests      uint64  `json:"requests"`
	Errors        uint64  `json:"errors"`
	AvgMicros     uint64  `json:"avgMicros"`
}

func (a *App) recordHealth(ctx context.Context, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var v HealthSample
	v.At = now.Unix() / 300 * 300
	// A repeated startup in the same interval should not overwrite a sample.
	var existing bool
	if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM health_samples WHERE at=?)", v.At).Scan(&existing); err != nil || existing {
		return err
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	v.HeapBytes = mem.Alloc
	v.Goroutines = runtime.NumGoroutine()
	v.Connections = a.hub.connectionCount()
	if x, e := os.Stat(dbPath(a.cfg.DataDir)); e == nil {
		v.DatabaseBytes = x.Size()
	}
	if x, e := os.Stat(filepath.Join(a.cfg.DataDir, "gochat.sqlite-wal")); e == nil {
		v.WALBytes = x.Size()
	}
	if x, e := freeBytes(a.cfg.DataDir); e == nil {
		v.FreeDiskBytes = &x
	}
	if err := a.db.QueryRowContext(ctx, "SELECT (SELECT COALESCE(sum(size),0) FROM message_attachments WHERE content IS NOT NULL)+(SELECT COALESCE(sum(size),0) FROM message_ciphertexts WHERE envelope IS NOT NULL)").Scan(&v.PayloadBytes); err != nil {
		return err
	}
	a.metrics.mu.Lock()
	count, errors, micros := a.metrics.requests, a.metrics.errors, a.metrics.micros
	a.metrics.requests, a.metrics.errors, a.metrics.micros = 0, 0, 0
	a.metrics.mu.Unlock()
	v.Requests = count
	v.Errors = errors
	if count > 0 {
		v.AvgMicros = micros / count
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err == nil {
		_, err = tx.Exec("INSERT OR IGNORE INTO health_samples(at,db_bytes,wal_bytes,payload_bytes,free_disk_bytes,heap_bytes,goroutines,sockets,requests,errors,avg_micros) VALUES(?,?,?,?,?,?,?,?,?,?,?)", v.At, v.DatabaseBytes, v.WALBytes, v.PayloadBytes, v.FreeDiskBytes, v.HeapBytes, v.Goroutines, v.Connections, v.Requests, v.Errors, v.AvgMicros)
		if err == nil {
			_, err = tx.Exec("DELETE FROM health_samples WHERE at < ? OR at NOT IN (SELECT at FROM health_samples ORDER BY at DESC LIMIT ?)", v.At-(healthSampleCount-1)*300, healthSampleCount)
		}
		if err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
	}
	if err != nil {
		a.metrics.mu.Lock()
		a.metrics.requests += count
		a.metrics.errors += errors
		a.metrics.micros += micros
		a.metrics.mu.Unlock()
	}
	return err
}
func (a *App) adminHealthHistory(w http.ResponseWriter, r *http.Request, u User, _ string) {
	rows, err := a.db.QueryContext(r.Context(), "SELECT at,db_bytes,wal_bytes,payload_bytes,free_disk_bytes,heap_bytes,goroutines,sockets,requests,errors,avg_micros FROM health_samples WHERE at>=? ORDER BY at ASC LIMIT ?", time.Now().Unix()/300*300-(healthSampleCount-1)*300, healthSampleCount)
	if err != nil {
		a.internal(w, err)
		return
	}
	defer rows.Close()
	out := []HealthSample{}
	for rows.Next() {
		var v HealthSample
		var disk sql.NullInt64
		err = rows.Scan(&v.At, &v.DatabaseBytes, &v.WALBytes, &v.PayloadBytes, &disk, &v.HeapBytes, &v.Goroutines, &v.Connections, &v.Requests, &v.Errors, &v.AvgMicros)
		if err != nil {
			a.internal(w, err)
			return
		}
		if disk.Valid && disk.Int64 >= 0 {
			x := uint64(disk.Int64)
			v.FreeDiskBytes = &x
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, out)
}
