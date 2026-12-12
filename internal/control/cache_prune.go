package control

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/redis/go-redis/v9"
	"os"
	"path/filepath"
	"strings"
)

type CachePruneResult struct {
	RedisDisabled bool `json:"redis_disabled,omitempty"`
	DryRun        bool `json:"dry_run"`
	Scanned       int  `json:"scanned"`
	Kept          int  `json:"kept"`
	Removed       int  `json:"removed"`
	WouldRemove   int  `json:"would_remove"`
}

// PrunePresentationCache reads state without changing it. It never instantiates
// a server, revokes login sessions, deletes history or operates on PC processes.
func PrunePresentationCache(ctx context.Context, cfg Config, dryRun bool) (CachePruneResult, error) {
	result := CachePruneResult{DryRun: dryRun}
	if cfg.Redis.Address == "" {
		result.RedisDisabled = true
		return result, nil
	}
	secret, err := os.ReadFile(filepath.Join(cfg.DataDir, "secret"))
	if err != nil || len(secret) != 32 {
		return result, errors.New("cache cleanup requires the existing data/secret")
	}
	records, err := connectRecords(cfg.DataDir, cfg.Database, true)
	if err != nil {
		return result, err
	}
	defer records.db.Close()
	store := Store{secret: secret}
	raw, err := records.load(store.Group("AgentTeam database v1"))
	if err != nil {
		return result, err
	}
	var state diskState
	if json.Unmarshal(raw, &state) != nil || state.Version != 1 || state.Devices == nil || state.Threads == nil {
		return result, errors.New("invalid state; cache cleanup refused")
	}
	cache, err := newViewCache(cfg.Redis, string(secret)+strings.TrimRight(cfg.PublicURL, "/"))
	if err != nil {
		return result, err
	}
	defer cache.redis.Close()
	return cache.pruneRedis(ctx, state, dryRun)
}

func (c *viewCache) pruneRedis(ctx context.Context, state diskState, dryRun bool) (CachePruneResult, error) {
	result := CachePruneResult{DryRun: dryRun}
	var cursor uint64
	for {
		keys, next, err := c.redis.Scan(ctx, cursor, c.prefix+"*", 100).Result()
		if err != nil {
			return result, errors.New("Redis cache scan failed")
		}
		for _, key := range keys {
			result.Scanned++
			size, err := c.redis.StrLen(ctx, key).Result()
			if err != nil {
				return result, errors.New("Redis cache inspection failed")
			}
			keep := false
			if size > 0 && size <= 8*1024*1024 {
				raw, err := c.redis.Get(ctx, key).Bytes()
				if err != nil {
					// Expiry during the scan is normal; do not manufacture an error or delete.
					if errors.Is(err, redis.Nil) {
						continue
					}
					return result, errors.New("Redis cache read failed")
				}
				var snapshot struct {
					Group  string `json:"group"`
					Device string `json:"device"`
					ID     string `json:"id"`
				}
				if json.Unmarshal(raw, &snapshot) == nil {
					thread := state.Threads[threadKey(snapshot.Device, snapshot.ID)]
					device := state.Devices[snapshot.Device]
					keep = thread != nil && device != nil && thread.Group == snapshot.Group && device.Group == snapshot.Group && key == c.key(Thread{Group: snapshot.Group, DeviceID: snapshot.Device, ID: snapshot.ID}, "latest")
				}
			}
			if keep {
				result.Kept++
				continue
			}
			result.WouldRemove++
			if !dryRun {
				n, err := c.redis.Unlink(ctx, key).Result()
				if err != nil {
					return result, errors.New("Redis cache cleanup failed")
				}
				result.Removed += int(n)
			}
		}
		cursor = next
		if cursor == 0 {
			return result, nil
		}
	}
}
