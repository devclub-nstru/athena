package infraops

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
)

// RedisInfoResponse holds parsed runtime metrics from Redis INFO + DBSIZE.
type RedisInfoResponse struct {
	Version          string  `json:"version"`
	Role             string  `json:"role"`
	UptimeSeconds    int64   `json:"uptime_seconds"`
	ConnectedClients int64   `json:"connected_clients"`
	UsedMemoryBytes  int64   `json:"used_memory_bytes"`
	UsedMemoryHuman  string  `json:"used_memory_human"`
	TotalKeys        int64   `json:"total_keys"`
	KeyspaceHits     int64   `json:"keyspace_hits"`
	KeyspaceMisses   int64   `json:"keyspace_misses"`
	HitRatePercent   float64 `json:"hit_rate_percent"`
	AOFEnabled       bool    `json:"aof_enabled"`
}

// RedisService performs runtime administration inside running Redis workloads.
type RedisService struct {
	targets TargetResolver
	exec    ContainerExecutor
	auditor Auditor
	logger  *slog.Logger
}

// NewRedisService creates a RedisService behind narrow target and exec seams.
func NewRedisService(targets TargetResolver, exec ContainerExecutor, auditor Auditor, logger *slog.Logger) *RedisService {
	if logger == nil {
		logger = slog.Default()
	}
	return &RedisService{
		targets: targets,
		exec:    exec,
		auditor: auditor,
		logger:  logger,
	}
}

func (s *RedisService) resolve(ctx context.Context, workloadID string) (containerID, password string, err error) {
	target, err := s.targets.ResolveExecTarget(ctx, workloadID, "redis")
	if err != nil {
		return "", "", err
	}
	return target.ContainerID, target.Env["REDIS_PASSWORD"], nil
}

func (s *RedisService) recordAudit(ctx context.Context, ev audit.Event) {
	if s.auditor != nil {
		s.auditor.Record(ctx, ev)
	}
}

// GetInfo queries live metrics from a running Redis workload via redis-cli INFO + DBSIZE.
func (s *RedisService) GetInfo(ctx context.Context, workloadID string) (*RedisInfoResponse, error) {
	containerID, password, err := s.resolve(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	args := []string{"redis-cli", "--no-auth-warning"}
	if password != "" {
		args = append(args, "-a", password)
	}
	infoOut, err := s.exec.ExecInContainer(ctx, containerID, append(append([]string{}, args...), "INFO"))
	if err != nil {
		s.logger.Warn("redis INFO failed", "workload_id", workloadID, "error", err)
		return nil, apperror.ServiceUnavailable("redis_exec_failed", "failed to fetch Redis INFO")
	}

	kv := make(map[string]string)
	for _, line := range strings.Split(infoOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			kv[k] = v
		}
	}

	var totalKeys int64
	if dbsizeOut, err := s.exec.ExecInContainer(ctx, containerID, append(append([]string{}, args...), "DBSIZE")); err == nil {
		totalKeys, _ = strconv.ParseInt(strings.TrimSpace(dbsizeOut), 10, 64)
	}

	uptime, _ := strconv.ParseInt(kv["uptime_in_seconds"], 10, 64)
	clients, _ := strconv.ParseInt(kv["connected_clients"], 10, 64)
	memBytes, _ := strconv.ParseInt(kv["used_memory"], 10, 64)
	hits, _ := strconv.ParseInt(kv["keyspace_hits"], 10, 64)
	misses, _ := strconv.ParseInt(kv["keyspace_misses"], 10, 64)

	hitRate := 0.0
	if hits+misses > 0 {
		hitRate = float64(hits) / float64(hits+misses) * 100.0
	}

	return &RedisInfoResponse{
		Version:          kv["redis_version"],
		Role:             kv["role"],
		UptimeSeconds:    uptime,
		ConnectedClients: clients,
		UsedMemoryBytes:  memBytes,
		UsedMemoryHuman:  kv["used_memory_human"],
		TotalKeys:        totalKeys,
		KeyspaceHits:     hits,
		KeyspaceMisses:   misses,
		HitRatePercent:   hitRate,
		AOFEnabled:       kv["aof_enabled"] == "1",
	}, nil
}

// Flush executes FLUSHALL on a running Redis workload and records an audit event.
func (s *RedisService) Flush(ctx context.Context, actorID, actorRole, workloadID string) error {
	containerID, password, err := s.resolve(ctx, workloadID)
	if err != nil {
		return err
	}
	args := []string{"redis-cli", "--no-auth-warning"}
	if password != "" {
		args = append(args, "-a", password)
	}
	args = append(args, "FLUSHALL")

	if _, err := s.exec.ExecInContainer(ctx, containerID, args); err != nil {
		s.logger.Warn("redis FLUSHALL failed", "workload_id", workloadID, "error", err)
		return apperror.ServiceUnavailable("redis_exec_failed", "failed to flush Redis")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"redis_action": "flushall"},
	})
	return nil
}
