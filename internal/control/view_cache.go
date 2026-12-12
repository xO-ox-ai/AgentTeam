package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisConfig struct {
	Address    string `json:"address"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	DB         int    `json:"db"`
	TLS        bool   `json:"tls,omitempty"`
	TTLSeconds int    `json:"ttl_seconds"`
}
type viewSnapshot struct {
	Group    string        `json:"group"`
	Device   string        `json:"device"`
	ID       string        `json:"id"`
	Revision string        `json:"revision"`
	SyncedAt time.Time     `json:"synced_at"`
	Messages []ChatMessage `json:"messages"`
}
type viewEntry struct {
	data    []byte
	used    time.Time
	redisAt time.Time
}
type viewCache struct {
	ops     sync.RWMutex
	blocked map[string]bool
	mu      sync.Mutex
	entries map[string]viewEntry
	bytes   int
	prefix  string
	ttl     time.Duration
	redis   *redis.Client
}

func digest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func newViewCache(cfg RedisConfig, namespace string) (*viewCache, error) {
	if cfg.TTLSeconds == 0 {
		cfg.TTLSeconds = 900
	}
	if cfg.TTLSeconds < 60 || cfg.TTLSeconds > 86400 || cfg.DB < 0 {
		return nil, errors.New("invalid Redis cache settings")
	}
	c := &viewCache{blocked: map[string]bool{}, entries: map[string]viewEntry{}, prefix: "agentteam:history:v2:" + digest([]byte(namespace)) + ":", ttl: time.Duration(cfg.TTLSeconds) * time.Second}
	if cfg.Address != "" {
		if _, _, err := net.SplitHostPort(cfg.Address); err != nil {
			return nil, errors.New("Redis address must be host:port")
		}
		options := &redis.Options{Addr: cfg.Address, Username: cfg.Username, Password: cfg.Password, DB: cfg.DB, DialTimeout: 500 * time.Millisecond, ReadTimeout: 500 * time.Millisecond, WriteTimeout: 500 * time.Millisecond, MaxRetries: -1, ContextTimeoutEnabled: true, Protocol: 2, DisableIdentity: true}
		if cfg.TLS {
			options.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		c.redis = redis.NewClient(options)
	}
	return c, nil
}
func (c *viewCache) key(t Thread, revision string) string {
	return c.prefix + digest([]byte(t.Group+"\x00"+t.DeviceID+"\x00"+t.ID)) + ":" + revision
}
func (c *viewCache) remember(key string, data []byte) {
	if len(data) > 8*1024*1024 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	redisAt := time.Time{}
	if old, ok := c.entries[key]; ok {
		c.bytes -= len(old.data)
		redisAt = old.redisAt
	}
	c.entries[key] = viewEntry{data: data, used: now, redisAt: redisAt}
	c.bytes += len(data)
	for c.bytes > 32*1024*1024 || len(c.entries) > 64 {
		oldest := ""
		var stamp time.Time
		for k, v := range c.entries {
			if oldest == "" || v.used.Before(stamp) {
				oldest = k
				stamp = v.used
			}
		}
		c.bytes -= len(c.entries[oldest].data)
		delete(c.entries, oldest)
	}
}
func (c *viewCache) load(ctx context.Context, t Thread, revision string) (viewSnapshot, bool) {
	c.ops.RLock()
	defer c.ops.RUnlock()
	c.mu.Lock()
	blocked := c.blocked[t.Group+"\x00"+t.DeviceID]
	c.mu.Unlock()
	if blocked {
		return viewSnapshot{}, false
	}
	key := c.key(t, revision)
	now := time.Now()
	c.mu.Lock()
	entry, ok := c.entries[key]
	if ok && now.Sub(entry.used) > c.ttl {
		c.bytes -= len(entry.data)
		delete(c.entries, key)
		ok = false
	}
	if ok {
		entry.used = now
		c.entries[key] = entry
	}
	c.mu.Unlock()
	var raw []byte
	if ok {
		raw = entry.data
	} else if c.redis != nil && revision == "latest" {
		work, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
		defer cancel()
		raw, _ = c.redis.GetEx(work, key, c.ttl).Bytes()
		if len(raw) > 8*1024*1024 {
			return viewSnapshot{}, false
		}
		if len(raw) > 0 {
			c.remember(key, raw)
		}
	}
	var snapshot viewSnapshot
	if json.Unmarshal(raw, &snapshot) != nil || snapshot.Group != t.Group || snapshot.Device != t.DeviceID || snapshot.ID != t.ID {
		return viewSnapshot{}, false
	}
	return snapshot, true
}
func (c *viewCache) save(ctx context.Context, t Thread, snapshot viewSnapshot, latest bool) {
	c.ops.RLock()
	defer c.ops.RUnlock()
	c.mu.Lock()
	blocked := c.blocked[t.Group+"\x00"+t.DeviceID]
	c.mu.Unlock()
	if blocked {
		return
	}
	raw, err := json.Marshal(snapshot)
	if err != nil || len(raw) > 8*1024*1024 {
		return
	}
	// Redis keeps one expiring display snapshot per thread. Historical revisions
	// live only in the bounded local LRU, avoiding a Redis copy on every token.
	keys := []string{c.key(t, snapshot.Revision)}
	if latest {
		keys = []string{c.key(t, "latest")}
	}
	changed := false
	c.mu.Lock()
	for _, key := range keys {
		v, ok := c.entries[key]
		if !ok || !bytes.Equal(v.data, raw) || time.Since(v.redisAt) > time.Minute {
			changed = true
		}
	}
	c.mu.Unlock()
	for _, key := range keys {
		c.remember(key, raw)
	}
	if c.redis != nil && latest && changed {
		work, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
		defer cancel()
		pipe := c.redis.Pipeline()
		for _, key := range keys {
			pipe.Set(work, key, raw, c.ttl)
		}
		if _, err := pipe.Exec(work); err == nil {
			c.mu.Lock()
			for _, key := range keys {
				v, ok := c.entries[key]
				if ok {
					v.redisAt = time.Now()
					c.entries[key] = v
				}
			}
			c.mu.Unlock()
		}
	}
}

type threadView struct {
	Thread
	Revision     string   `json:"revision"`
	Delta        bool     `json:"delta,omitempty"`
	BaseRevision string   `json:"base_revision,omitempty"`
	Order        []string `json:"order,omitempty"`
	Removed      []string `json:"removed,omitempty"`
	HasMore      bool     `json:"has_more"`
	MessageCount int      `json:"message_count"`
}

func (s *Server) writeThreadView(w http.ResponseWriter, r *http.Request, t Thread) {
	s.store.mu.Lock()
	device := s.store.data.Devices[t.DeviceID]
	cacheable := device != nil && device.Group == t.Group
	cwd := t.CWD
	if cwd == "" && cacheable {
		for _, project := range device.Projects {
			if project.ID == t.ProjectID {
				cwd = project.Path
				break
			}
		}
	}
	s.store.mu.Unlock()
	t.Messages = displayMessages(t.Messages)
	for i := range t.Messages {
		addReportedMessageFiles(&t.Messages[i], cwd)
	}
	// Redis contains filtered presentation data only. Raw provider responses,
	// bearer credentials and authorization decisions never enter this cache.
	all := t.Messages
	fullRaw, _ := json.Marshal(all)
	fullRevision := digest(fullRaw)
	full := viewSnapshot{Group: t.Group, Device: t.DeviceID, ID: t.ID, Revision: fullRevision, SyncedAt: t.LastSyncedAt, Messages: all}
	if cacheable {
		s.views.save(r.Context(), t, full, true)
	}
	limit := 60
	if value, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && value >= 1 && value <= 5000 {
		limit = value
	}
	if len(t.Messages) > limit {
		t.Messages = t.Messages[len(t.Messages)-limit:]
	}
	raw, _ := json.Marshal(t.Messages)
	revision := digest(raw)
	snapshot := viewSnapshot{Group: t.Group, Device: t.DeviceID, ID: t.ID, Revision: revision, SyncedAt: t.LastSyncedAt, Messages: t.Messages}
	out := threadView{Thread: t, Revision: revision, MessageCount: len(all), HasMore: len(all) > len(t.Messages)}
	if base := r.URL.Query().Get("since"); cacheable && len(base) == 64 {
		if old, ok := s.views.load(r.Context(), t, base); ok {
			oldMessages := map[string]ChatMessage{}
			for _, m := range old.Messages {
				oldMessages[messageKey(m)] = m
			}
			changed := []ChatMessage{}
			out.Order = []string{}
			out.Removed = []string{}
			for _, m := range t.Messages {
				key := messageKey(m)
				out.Order = append(out.Order, key)
				if prior, exists := oldMessages[key]; !exists || !reflect.DeepEqual(prior, m) {
					changed = append(changed, m)
				}
				delete(oldMessages, key)
			}
			for key := range oldMessages {
				out.Removed = append(out.Removed, key)
			}
			out.Delta = true
			out.BaseRevision = base
			out.Messages = changed
		}
	}
	if cacheable {
		s.views.save(r.Context(), t, snapshot, false)
	}
	writeJSON(w, 200, out)
}

func (c *viewCache) prune() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, value := range c.entries {
		if time.Since(value.used) > c.ttl {
			c.bytes -= len(value.data)
			delete(c.entries, key)
		}
	}
}

// Serialize revocation with cache operations so an already-started HTTP read
// cannot repopulate this device's cache after deletion has completed.
func (c *viewCache) dropDevice(ctx context.Context, group, device string, threads []Thread) error {
	c.ops.Lock()
	defer c.ops.Unlock()
	roots := map[string]bool{}
	for _, t := range threads {
		if t.Group == group && t.DeviceID == device {
			roots[c.key(t, "")] = true
		}
	}
	matches := func(key string) bool { at := strings.LastIndexByte(key, ':'); return at >= 0 && roots[key[:at+1]] }
	c.mu.Lock()
	c.blocked[group+"\x00"+device] = true
	for key, entry := range c.entries {
		if matches(key) {
			c.bytes -= len(entry.data)
			delete(c.entries, key)
		}
	}
	c.mu.Unlock()
	if c.redis == nil || len(roots) == 0 {
		return nil
	}
	var cursor uint64
	for {
		keys, next, err := c.redis.Scan(ctx, cursor, c.prefix+"*", 100).Result()
		if err != nil {
			return errors.New("Redis device cache cleanup failed")
		}
		remove := []string{}
		for _, key := range keys {
			if matches(key) {
				remove = append(remove, key)
			}
		}
		if len(remove) > 0 {
			if err := c.redis.Unlink(ctx, remove...).Err(); err != nil {
				return errors.New("Redis device cache cleanup failed")
			}
		}
		cursor = next
		if cursor == 0 {
			return nil
		}
	}
}
