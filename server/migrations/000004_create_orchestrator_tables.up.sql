CREATE TYPE workload_kind AS ENUM ('service', 'infra');
CREATE TYPE workload_status AS ENUM (
    'pending',
    'pulling',
    'waiting_deps',
    'running',
    'degraded',
    'stopped',
    'failed'
);

CREATE TABLE projects (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_projects_updated_at
    BEFORE UPDATE ON projects
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TABLE workloads (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id       UUID REFERENCES projects(id) ON DELETE SET NULL,
    kind             workload_kind NOT NULL DEFAULT 'service',
    name             TEXT NOT NULL,
    slug             TEXT NOT NULL UNIQUE,
    image            TEXT NOT NULL,
    desired_replicas INT NOT NULL DEFAULT 1 CHECK (desired_replicas >= 0),
    status           workload_status NOT NULL DEFAULT 'pending',
    last_error       TEXT NOT NULL DEFAULT '',
    created_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_workloads_project_id ON workloads (project_id);
CREATE INDEX idx_workloads_kind ON workloads (kind);
CREATE INDEX idx_workloads_status ON workloads (status);

CREATE TRIGGER trg_workloads_updated_at
    BEFORE UPDATE ON workloads
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TABLE project_infra (
    project_id  UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    workload_id UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, workload_id)
);

CREATE TABLE workload_ports (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workload_id    UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    container_port INT NOT NULL CHECK (container_port BETWEEN 1 AND 65535),
    host_port      INT CHECK (host_port IS NULL OR host_port BETWEEN 1 AND 65535),
    protocol       TEXT NOT NULL DEFAULT 'tcp' CHECK (protocol IN ('tcp', 'udp'))
);

CREATE INDEX idx_workload_ports_workload_id ON workload_ports (workload_id);

CREATE TABLE workload_env_vars (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workload_id     UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    key             TEXT NOT NULL,
    value_encrypted TEXT NOT NULL,
    is_secret       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workload_id, key)
);

CREATE TRIGGER trg_workload_env_vars_updated_at
    BEFORE UPDATE ON workload_env_vars
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TABLE workload_dependencies (
    workload_id   UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    depends_on_id UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    CHECK (workload_id <> depends_on_id),
    PRIMARY KEY (workload_id, depends_on_id)
);

CREATE INDEX idx_workload_dependencies_depends_on ON workload_dependencies (depends_on_id);

CREATE TABLE workload_instances (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workload_id    UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    replica_index  INT NOT NULL CHECK (replica_index >= 0),
    container_id   TEXT NOT NULL UNIQUE,
    container_name TEXT NOT NULL,
    node_name      TEXT NOT NULL DEFAULT 'local',
    state          TEXT NOT NULL DEFAULT 'created',
    health_status  TEXT NOT NULL DEFAULT 'none',
    host_ports     JSONB NOT NULL DEFAULT '[]'::jsonb,
    last_checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workload_id, replica_index)
);

CREATE INDEX idx_workload_instances_workload_id ON workload_instances (workload_id);

CREATE TRIGGER trg_workload_instances_updated_at
    BEFORE UPDATE ON workload_instances
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();
