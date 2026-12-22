package runtime

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	dockerHealthyInterval = 15 * time.Second
	dockerInitialBackoff  = 2 * time.Second
	dockerMaxBackoff      = 30 * time.Second
)

// DockerClient talks directly to the Docker Engine HTTP API over a Unix socket
// or TCP host with zero external dependencies.
type DockerClient struct {
	httpClient *http.Client
	baseURL    string
	logger     *slog.Logger
	healthy    atomic.Bool
}

// NewDockerClient creates a Docker Engine client. If host is empty, it
// auto-detects /var/run/docker.sock or ~/.docker/run/docker.sock.
func NewDockerClient(ctx context.Context, host string, logger *slog.Logger) (*DockerClient, error) {
	if logger == nil {
		logger = slog.Default()
	}
	host = resolveDockerHost(host)

	var transport *http.Transport
	var baseURL string

	switch {
	case strings.HasPrefix(host, "unix://"):
		sockPath := strings.TrimPrefix(host, "unix://")
		baseURL = "http://docker"
		transport = &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sockPath)
			},
		}
	case strings.HasPrefix(host, "tcp://"), strings.HasPrefix(host, "http://"), strings.HasPrefix(host, "https://"):
		u, err := url.Parse(host)
		if err != nil {
			return nil, fmt.Errorf("parse DOCKER_HOST %q: %w", host, err)
		}
		scheme := u.Scheme
		if scheme == "tcp" {
			scheme = "http"
		}
		baseURL = scheme + "://" + u.Host
		transport = &http.Transport{}
	default:
		return nil, fmt.Errorf("unsupported DOCKER_HOST %q (expected unix:// or tcp://)", host)
	}

	client := &DockerClient{
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   2 * time.Minute,
		},
		baseURL: baseURL,
		logger:  logger,
	}

	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx); err != nil {
		client.healthy.Store(false)
		logger.Warn("docker daemon unreachable at startup; starting in degraded mode", "host", host, "error", err)
	} else {
		client.healthy.Store(true)
	}

	return client, nil
}

func resolveDockerHost(configured string) string {
	if h := strings.TrimSpace(configured); h != "" {
		return h
	}
	if _, err := os.Stat("/var/run/docker.sock"); err == nil {
		return "unix:///var/run/docker.sock"
	}
	if home, err := os.UserHomeDir(); err == nil {
		colimaOrDesktop := filepath.Join(home, ".docker", "run", "docker.sock")
		if _, err := os.Stat(colimaOrDesktop); err == nil {
			return "unix://" + colimaOrDesktop
		}
	}
	return "unix:///var/run/docker.sock"
}

func (d *DockerClient) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+"/_ping", nil)
	if err != nil {
		return err
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		d.healthy.Store(false)
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		d.healthy.Store(false)
		return fmt.Errorf("docker ping returned status %d", resp.StatusCode)
	}
	d.healthy.Store(true)
	return nil
}

func (d *DockerClient) IsHealthy() bool {
	if d == nil {
		return false
	}
	return d.healthy.Load()
}

func (d *DockerClient) StartMonitor(ctx context.Context) {
	if d == nil {
		return
	}
	go func() {
		backoff := dockerInitialBackoff
		for {
			wait := dockerHealthyInterval
			if !d.healthy.Load() {
				wait = backoff
			}
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}

			wasHealthy := d.healthy.Load()
			pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := d.Ping(pingCtx)
			cancel()

			if err != nil {
				if ctx.Err() != nil {
					return
				}
				if wasHealthy {
					d.logger.Warn("docker daemon connection lost; entering degraded mode", "error", err)
					backoff = dockerInitialBackoff
				} else {
					backoff *= 2
					if backoff > dockerMaxBackoff {
						backoff = dockerMaxBackoff
					}
				}
				continue
			}

			backoff = dockerInitialBackoff
			if !wasHealthy {
				d.logger.Info("docker daemon connection restored")
			}
		}
	}()
}

func (d *DockerClient) EnsureNetwork(ctx context.Context, name string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+"/networks/"+url.PathEscape(name), nil)
	if err != nil {
		return err
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}

	payload := map[string]any{
		"Name":           name,
		"CheckDuplicate": true,
		"Driver":         "bridge",
		"Labels": map[string]string{
			LabelManaged: "true",
		},
	}
	return d.doJSON(ctx, http.MethodPost, "/networks/create", payload, nil, http.StatusCreated, http.StatusOK)
}

func (d *DockerClient) PullImage(ctx context.Context, image string) error {
	q := url.Values{}
	q.Set("fromImage", image)
	endpoint := d.baseURL + "/images/create?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("pull image %q: %w", image, err)
	}
	defer resp.Body.Close()

	// Drain streaming JSON lines and fail if Docker reports an error event.
	dec := json.NewDecoder(resp.Body)
	for {
		var event struct {
			Error string `json:"error"`
		}
		err := dec.Decode(&event)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			break
		}
		if event.Error != "" {
			return fmt.Errorf("pull image %q: %s", image, event.Error)
		}
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("pull image %q failed with status %d", image, resp.StatusCode)
	}
	return nil
}

func (d *DockerClient) CreateAndStartContainer(ctx context.Context, spec ContainerSpec) (string, error) {
	exposedPorts := make(map[string]struct{}, len(spec.Ports))
	portBindings := make(map[string][]map[string]string, len(spec.Ports))
	for _, p := range spec.Ports {
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		key := fmt.Sprintf("%d/%s", p.ContainerPort, proto)
		exposedPorts[key] = struct{}{}
		if p.BindHost && p.HostPort > 0 {
			portBindings[key] = []map[string]string{
				{"HostPort": strconv.Itoa(p.HostPort)},
			}
		} else if p.BindHost {
			portBindings[key] = []map[string]string{
				{"HostPort": ""},
			}
		}
	}

	labels := map[string]string{
		LabelManaged:      "true",
		LabelWorkloadID:   spec.WorkloadID,
		LabelWorkloadName: spec.WorkloadName,
		LabelReplicaIndex: strconv.Itoa(spec.ReplicaIndex),
	}
	if spec.SpecHash != "" {
		labels[LabelSpecHash] = spec.SpecHash
	}

	binds := make([]string, 0, len(spec.Volumes))
	for _, v := range spec.Volumes {
		if v.VolumeName != "" && v.ContainerPath != "" {
			binds = append(binds, v.VolumeName+":"+v.ContainerPath)
		}
	}

	body := map[string]any{
		"Image":        spec.Image,
		"Env":          spec.Env,
		"Labels":       labels,
		"ExposedPorts": exposedPorts,
		"HostConfig": map[string]any{
			"PortBindings": portBindings,
			"Binds":        binds,
			"RestartPolicy": map[string]any{
				"Name": "unless-stopped",
			},
		},
	}

	if len(spec.Cmd) > 0 {
		body["Cmd"] = spec.Cmd
	}

	if spec.Network != "" {
		aliases := spec.Aliases
		if len(aliases) == 0 && spec.WorkloadName != "" {
			aliases = []string{spec.WorkloadName}
		}
		body["NetworkingConfig"] = map[string]any{
			"EndpointsConfig": map[string]any{
				spec.Network: map[string]any{
					"Aliases": aliases,
				},
			},
		}
	}

	var created struct {
		ID string `json:"Id"`
	}
	path := "/containers/create?name=" + url.QueryEscape(spec.Name)
	if err := d.doJSON(ctx, http.MethodPost, path, body, &created, http.StatusCreated); err != nil {
		return "", err
	}

	if err := d.doJSON(ctx, http.MethodPost, "/containers/"+created.ID+"/start", nil, nil, http.StatusNoContent, http.StatusNotModified); err != nil {
		_ = d.RemoveContainer(ctx, created.ID, true)
		return "", err
	}
	return created.ID, nil
}

func (d *DockerClient) StopContainer(ctx context.Context, containerID string, timeoutSeconds int) error {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 10
	}
	path := fmt.Sprintf("/containers/%s/stop?t=%d", containerID, timeoutSeconds)
	return d.doJSON(ctx, http.MethodPost, path, nil, nil, http.StatusNoContent, http.StatusNotModified, http.StatusNotFound)
}

func (d *DockerClient) RemoveContainer(ctx context.Context, containerID string, force bool) error {
	path := fmt.Sprintf("/containers/%s?force=%t&v=false", containerID, force)
	return d.doJSON(ctx, http.MethodDelete, path, nil, nil, http.StatusNoContent, http.StatusNotFound)
}

// RemoveVolume deletes a named Docker volume. Returns nil if it does not exist.
func (d *DockerClient) RemoveVolume(ctx context.Context, name string, force bool) error {
	path := fmt.Sprintf("/volumes/%s?force=%t", url.PathEscape(name), force)
	return d.doJSON(ctx, http.MethodDelete, path, nil, nil, http.StatusNoContent, http.StatusNotFound)
}

// ExecInContainer runs a command inside a running container and returns its
// combined stdout/stderr output.
func (d *DockerClient) ExecInContainer(ctx context.Context, containerID string, cmd []string) (string, error) {
	var created struct {
		ID string `json:"Id"`
	}
	createPayload := map[string]any{
		"AttachStdout": true,
		"AttachStderr": true,
		"Cmd":          cmd,
	}
	if err := d.doJSON(ctx, http.MethodPost, "/containers/"+url.PathEscape(containerID)+"/exec", createPayload, &created, http.StatusCreated); err != nil {
		return "", err
	}

	startBody, err := json.Marshal(map[string]any{"Detach": false, "Tty": false})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+"/exec/"+url.PathEscape(created.ID)+"/start", bytes.NewReader(startBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	output := demuxDockerLogs(raw)
	if resp.StatusCode >= 400 {
		return output, fmt.Errorf("exec start failed with %d: %s", resp.StatusCode, strings.TrimSpace(output))
	}

	var inspect struct {
		ExitCode int `json:"ExitCode"`
	}
	if err := d.doJSON(ctx, http.MethodGet, "/exec/"+url.PathEscape(created.ID)+"/json", nil, &inspect, http.StatusOK); err == nil && inspect.ExitCode != 0 {
		return output, fmt.Errorf("command exited with code %d: %s", inspect.ExitCode, strings.TrimSpace(output))
	}
	return output, nil
}

func (d *DockerClient) ListManagedContainers(ctx context.Context) ([]ContainerInfo, error) {
	filterJSON, _ := json.Marshal(map[string][]string{
		"label": {LabelManaged + "=true"},
	})
	return d.listContainers(ctx, "/containers/json?all=true&filters="+url.QueryEscape(string(filterJSON)))
}

// ListAllContainers returns every container visible on the Docker daemon,
// marking Athena-managed ones via the athena.managed label.
func (d *DockerClient) ListAllContainers(ctx context.Context) ([]ContainerInfo, error) {
	return d.listContainers(ctx, "/containers/json?all=true")
}

func (d *DockerClient) listContainers(ctx context.Context, path string) ([]ContainerInfo, error) {
	var raw []struct {
		ID     string            `json:"Id"`
		Names  []string          `json:"Names"`
		Image  string            `json:"Image"`
		State  string            `json:"State"`
		Status string            `json:"Status"`
		Labels map[string]string `json:"Labels"`
		Ports  []struct {
			PublicPort int `json:"PublicPort"`
		} `json:"Ports"`
	}
	if err := d.doJSON(ctx, http.MethodGet, path, nil, &raw, http.StatusOK); err != nil {
		return nil, err
	}

	out := make([]ContainerInfo, 0, len(raw))
	for _, c := range raw {
		idx, _ := strconv.Atoi(c.Labels[LabelReplicaIndex])
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		var hostPorts []int
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				hostPorts = append(hostPorts, p.PublicPort)
			}
		}
		health := "none"
		lowerStatus := strings.ToLower(c.Status)
		switch {
		case strings.Contains(lowerStatus, "(healthy)"):
			health = "healthy"
		case strings.Contains(lowerStatus, "(unhealthy)"):
			health = "unhealthy"
		case strings.Contains(lowerStatus, "(health: starting)"):
			health = "starting"
		}
		out = append(out, ContainerInfo{
			ID:           c.ID,
			Name:         name,
			Image:        c.Image,
			Managed:      c.Labels[LabelManaged] == "true",
			WorkloadID:   c.Labels[LabelWorkloadID],
			WorkloadName: c.Labels[LabelWorkloadName],
			ReplicaIndex: idx,
			SpecHash:     c.Labels[LabelSpecHash],
			State:        strings.ToLower(c.State),
			HealthStatus: health,
			HostPorts:    hostPorts,
		})
	}
	return out, nil
}

// InspectDaemonInfo queries GET /info for Docker daemon metadata and capacity.
func (d *DockerClient) InspectDaemonInfo(ctx context.Context) (*DaemonInfo, error) {
	var raw struct {
		ServerVersion     string `json:"ServerVersion"`
		OperatingSystem   string `json:"OperatingSystem"`
		Architecture      string `json:"Architecture"`
		NCPU              int    `json:"NCPU"`
		MemTotal          uint64 `json:"MemTotal"`
		Containers        int    `json:"Containers"`
		ContainersRunning int    `json:"ContainersRunning"`
	}
	if err := d.doJSON(ctx, http.MethodGet, "/info", nil, &raw, http.StatusOK); err != nil {
		return nil, err
	}
	return &DaemonInfo{
		Version:           raw.ServerVersion,
		OperatingSystem:   raw.OperatingSystem,
		Architecture:      raw.Architecture,
		NCPUs:             raw.NCPU,
		MemTotalBytes:     raw.MemTotal,
		ContainersTotal:   raw.Containers,
		ContainersRunning: raw.ContainersRunning,
	}, nil
}

// GetContainerStats queries GET /containers/{id}/stats?stream=false and
// computes CPU %, working-set memory, network I/O, and block I/O totals.
func (d *DockerClient) GetContainerStats(ctx context.Context, containerID string) (*ContainerStats, error) {
	var raw struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage  uint64   `json:"total_usage"`
				PercpuUsage []uint64 `json:"percpu_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
			OnlineCPUs     uint32 `json:"online_cpus"`
		} `json:"cpu_stats"`
		PreCPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
		} `json:"precpu_stats"`
		MemoryStats struct {
			Usage uint64            `json:"usage"`
			Limit uint64            `json:"limit"`
			Stats map[string]uint64 `json:"stats"`
		} `json:"memory_stats"`
		Networks map[string]struct {
			RxBytes uint64 `json:"rx_bytes"`
			TxBytes uint64 `json:"tx_bytes"`
		} `json:"networks"`
		BlkioStats struct {
			IoServiceBytesRecursive []struct {
				Op    string `json:"op"`
				Value uint64 `json:"value"`
			} `json:"io_service_bytes_recursive"`
		} `json:"blkio_stats"`
	}

	path := fmt.Sprintf("/containers/%s/stats?stream=false", containerID)
	if err := d.doJSON(ctx, http.MethodGet, path, nil, &raw, http.StatusOK); err != nil {
		return nil, err
	}

	cpuPct := 0.0
	cpuDelta := float64(raw.CPUStats.CPUUsage.TotalUsage) - float64(raw.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(raw.CPUStats.SystemCPUUsage) - float64(raw.PreCPUStats.SystemCPUUsage)
	onlineCPUs := float64(raw.CPUStats.OnlineCPUs)
	if onlineCPUs == 0 {
		onlineCPUs = float64(len(raw.CPUStats.CPUUsage.PercpuUsage))
	}
	if cpuDelta > 0 && sysDelta > 0 && onlineCPUs > 0 {
		cpuPct = (cpuDelta / sysDelta) * onlineCPUs * 100.0
	}

	memUsage := raw.MemoryStats.Usage
	if inactive, ok := raw.MemoryStats.Stats["inactive_file"]; ok && memUsage > inactive {
		memUsage -= inactive
	} else if cache, ok := raw.MemoryStats.Stats["cache"]; ok && memUsage > cache {
		memUsage -= cache
	}

	var netRx, netTx uint64
	for _, n := range raw.Networks {
		netRx += n.RxBytes
		netTx += n.TxBytes
	}

	var blkRead, blkWrite uint64
	for _, entry := range raw.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(entry.Op) {
		case "read":
			blkRead += entry.Value
		case "write":
			blkWrite += entry.Value
		}
	}

	return &ContainerStats{
		CPUPercent:       cpuPct,
		MemoryUsageBytes: memUsage,
		MemoryLimitBytes: raw.MemoryStats.Limit,
		NetRxBytes:       netRx,
		NetTxBytes:       netTx,
		BlockReadBytes:   blkRead,
		BlockWriteBytes:  blkWrite,
	}, nil
}

// GetContainerLogs fetches the last `tail` lines of stdout/stderr from a container,
// demultiplexing Docker's 8-byte binary frame headers when present.
func (d *DockerClient) GetContainerLogs(ctx context.Context, containerID string, tail int) (string, error) {
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	path := fmt.Sprintf("/containers/%s/logs?stdout=true&stderr=true&tail=%d&timestamps=true",
		url.PathEscape(containerID), tail)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("docker logs returned %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return demuxDockerLogs(raw), nil
}

// StreamContainerLogs opens a follow=true stdout/stderr stream from Docker.
// If tail == 0, only new log lines emitted after connecting are streamed.
// Callers must close the returned ReadCloser.
func (d *DockerClient) StreamContainerLogs(ctx context.Context, containerID string, tail int) (io.ReadCloser, error) {
	if tail < 0 || tail > 2000 {
		tail = 200
	}
	path := fmt.Sprintf("/containers/%s/logs?stdout=true&stderr=true&follow=true&tail=%d&timestamps=true",
		url.PathEscape(containerID), tail)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	streamClient := &http.Client{
		Transport: d.httpClient.Transport,
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("docker log stream returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return newDockerLogReader(resp.Body), nil
}

// dockerLogReader demultiplexes Docker's 8-byte framed log stream on the fly.
type dockerLogReader struct {
	src     io.ReadCloser
	pending bytes.Buffer
	header  [8]byte
	rawMode bool
	started bool
}

func newDockerLogReader(src io.ReadCloser) io.ReadCloser {
	return &dockerLogReader{src: src}
}

func (r *dockerLogReader) Read(p []byte) (int, error) {
	if r.pending.Len() > 0 {
		return r.pending.Read(p)
	}
	if r.rawMode {
		return r.src.Read(p)
	}
	if _, err := io.ReadFull(r.src, r.header[:]); err != nil {
		return 0, err
	}
	streamType := r.header[0]
	if !r.started && ((streamType != 0 && streamType != 1 && streamType != 2) || r.header[1] != 0 || r.header[2] != 0 || r.header[3] != 0) {
		// TTY / raw stream: pass bytes through directly.
		r.rawMode = true
		r.pending.Write(r.header[:])
		return r.pending.Read(p)
	}
	r.started = true
	size := int(binary.BigEndian.Uint32(r.header[4:8]))
	if size <= 0 {
		return 0, nil
	}
	if _, err := io.CopyN(&r.pending, r.src, int64(size)); err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	return r.pending.Read(p)
}

func (r *dockerLogReader) Close() error {
	return r.src.Close()
}

// demuxDockerLogs strips Docker Engine multiplexed stream headers ([type,0,0,0,size_be32]).
func demuxDockerLogs(raw []byte) string {
	if len(raw) < 8 {
		return string(raw)
	}
	// Heuristic: multiplexed frames start with stream type 0, 1, or 2 and three zero bytes.
	if (raw[0] != 0 && raw[0] != 1 && raw[0] != 2) || raw[1] != 0 || raw[2] != 0 || raw[3] != 0 {
		return string(raw)
	}
	var out bytes.Buffer
	pos := 0
	for pos+8 <= len(raw) {
		streamType := raw[pos]
		if (streamType != 0 && streamType != 1 && streamType != 2) ||
			raw[pos+1] != 0 || raw[pos+2] != 0 || raw[pos+3] != 0 {
			out.Write(raw[pos:])
			break
		}
		size := int(binary.BigEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if size < 0 || pos+size > len(raw) {
			out.Write(raw[pos:])
			break
		}
		out.Write(raw[pos : pos+size])
		pos += size
	}
	return out.String()
}

func (d *DockerClient) doJSON(ctx context.Context, method, path string, in, out any, okCodes ...int) error {
	var bodyReader io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, d.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}

	for _, code := range okCodes {
		if resp.StatusCode == code {
			if out != nil && len(respBody) > 0 {
				return json.Unmarshal(respBody, out)
			}
			return nil
		}
	}

	return fmt.Errorf("docker API %s %s returned %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(respBody)))
}
