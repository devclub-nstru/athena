package runtime

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func buildDockerFrame(streamType byte, payload string) []byte {
	hdr := make([]byte, 8)
	hdr[0] = streamType
	binary.BigEndian.PutUint32(hdr[4:8], uint32(len(payload)))
	return append(hdr, []byte(payload)...)
}

func TestDemuxDockerLogsAndStreamReader(t *testing.T) {
	framed := append(
		buildDockerFrame(1, "hello stdout\n"),
		buildDockerFrame(2, "warn stderr\n")...,
	)
	if got := demuxDockerLogs(framed); got != "hello stdout\nwarn stderr\n" {
		t.Fatalf("demuxDockerLogs(framed) = %q", got)
	}

	rawTTY := []byte("plain tty log line\n")
	if got := demuxDockerLogs(rawTTY); got != "plain tty log line\n" {
		t.Fatalf("demuxDockerLogs(rawTTY) = %q", got)
	}

	// Stream reader on multiplexed frames
	r := newDockerLogReader(io.NopCloser(bytes.NewReader(framed)))
	defer r.Close()
	gotBytes, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("dockerLogReader framed error: %v", err)
	}
	if string(gotBytes) != "hello stdout\nwarn stderr\n" {
		t.Fatalf("dockerLogReader framed = %q", string(gotBytes))
	}

	// Stream reader on raw TTY bytes
	rTTY := newDockerLogReader(io.NopCloser(bytes.NewReader(rawTTY)))
	defer rTTY.Close()
	gotTTY, err := io.ReadAll(rTTY)
	if err != nil {
		t.Fatalf("dockerLogReader raw error: %v", err)
	}
	if string(gotTTY) != "plain tty log line\n" {
		t.Fatalf("dockerLogReader raw = %q", string(gotTTY))
	}
}

func TestDockerClientStatsAndContainerParsing(t *testing.T) {
	var createdBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/containers/c1/stats"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cpu_stats": map[string]any{
					"cpu_usage":        map[string]any{"total_usage": 300},
					"system_cpu_usage": 1000,
					"online_cpus":      4,
				},
				"precpu_stats": map[string]any{
					"cpu_usage":        map[string]any{"total_usage": 100},
					"system_cpu_usage": 200,
				},
				"memory_stats": map[string]any{
					"usage": 500,
					"limit": 2000,
					"stats": map[string]any{"inactive_file": 100},
				},
				"networks": map[string]any{
					"eth0": map[string]any{"rx_bytes": 1200, "tx_bytes": 800},
				},
				"blkio_stats": map[string]any{
					"io_service_bytes_recursive": []map[string]any{
						{"op": "Read", "value": 4096},
						{"op": "Write", "value": 2048},
					},
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/containers/json"):
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"Id":     "c1",
					"Names":  []string{"/athena-pg-0"},
					"Image":  "postgres:18-alpine",
					"State":  "Running",
					"Status": "Up 5 minutes (healthy)",
					"Labels": map[string]string{
						LabelManaged:      "true",
						LabelWorkloadID:   "w1",
						LabelWorkloadName: "pg",
						LabelReplicaIndex: "0",
						LabelSpecHash:     "deadbeef12345678",
					},
					"Ports": []map[string]any{{"PublicPort": 5432}},
				},
			})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/containers/create"):
			_ = json.NewDecoder(r.Body).Decode(&createdBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": "new-cid"})
		case r.Method == http.MethodPost && r.URL.Path == "/containers/new-cid/start":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &DockerClient{
		httpClient: srv.Client(),
		baseURL:    srv.URL,
	}
	ctx := context.Background()

	// 1. Stats math: cpu = (200/800)*4*100 = 100.0%, mem = 500-100 = 400
	stats, err := client.GetContainerStats(ctx, "c1")
	if err != nil {
		t.Fatalf("GetContainerStats error: %v", err)
	}
	if stats.CPUPercent != 100.0 || stats.MemoryUsageBytes != 400 || stats.NetRxBytes != 1200 || stats.BlockReadBytes != 4096 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	// 2. Managed container label + health parsing
	list, err := client.ListManagedContainers(ctx)
	if err != nil {
		t.Fatalf("ListManagedContainers error: %v", err)
	}
	if len(list) != 1 || list[0].SpecHash != "deadbeef12345678" || list[0].HealthStatus != "healthy" || list[0].State != "running" {
		t.Fatalf("unexpected container info: %+v", list)
	}

	// 3. CreateAndStartContainer stamps spec_hash label and Cmd
	cid, err := client.CreateAndStartContainer(ctx, ContainerSpec{
		Name:         "athena-redis-0",
		Image:        "redis:8-alpine",
		Cmd:          []string{"redis-server", "--requirepass", "pw"},
		WorkloadID:   "w2",
		WorkloadName: "redis",
		ReplicaIndex: 0,
		SpecHash:     "abcd1234abcd1234",
	})
	if err != nil || cid != "new-cid" {
		t.Fatalf("CreateAndStartContainer = (%q, %v)", cid, err)
	}
	labels, _ := createdBody["Labels"].(map[string]any)
	if labels[LabelSpecHash] != "abcd1234abcd1234" {
		t.Fatalf("expected spec_hash label, got %v", labels)
	}
}
