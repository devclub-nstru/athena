package infraspec

import (
	"reflect"
	"testing"
)

func TestDockerVolumeName(t *testing.T) {
	if got := DockerVolumeName("shared-postgres", "pgdata"); got != "athena-shared-postgres-pgdata" {
		t.Fatalf("got %q, want athena-shared-postgres-pgdata", got)
	}
}

func TestPostgresSpecRuntime(t *testing.T) {
	spec := FindByID("postgres")
	if spec == nil {
		t.Fatal("postgres spec not found")
	}
	if cmd := spec.BuildCommand(map[string]string{"POSTGRES_DB": "app"}); cmd != nil {
		t.Fatalf("expected nil cmd for postgres, got %v", cmd)
	}
	vols := spec.ResolveVolumes(map[string]string{})
	if len(vols) != 1 || vols[0].Name != "pgdata" {
		t.Fatalf("expected pgdata volume, got %+v", vols)
	}
	for _, f := range spec.EnvFields {
		if !f.RequiresVolumeReset {
			t.Errorf("expected postgres env field %s to have RequiresVolumeReset=true", f.Key)
		}
	}
}

func TestRedisSpecRuntime(t *testing.T) {
	spec := FindByID("redis")
	if spec == nil {
		t.Fatal("redis spec not found")
	}

	envAOFOn := map[string]string{"REDIS_PASSWORD": "secret", "REDIS_AOF_ENABLED": "yes"}
	wantCmdOn := []string{"redis-server", "--requirepass", "secret", "--appendonly", "yes", "--dir", "/data"}
	if got := spec.BuildCommand(envAOFOn); !reflect.DeepEqual(got, wantCmdOn) {
		t.Fatalf("AOF on cmd = %v, want %v", got, wantCmdOn)
	}
	if vols := spec.ResolveVolumes(envAOFOn); len(vols) != 1 || vols[0].Name != "redisdata" {
		t.Fatalf("AOF on volumes = %+v, want [redisdata]", vols)
	}

	envAOFOff := map[string]string{"REDIS_PASSWORD": "secret", "REDIS_AOF_ENABLED": "no"}
	wantCmdOff := []string{"redis-server", "--requirepass", "secret"}
	if got := spec.BuildCommand(envAOFOff); !reflect.DeepEqual(got, wantCmdOff) {
		t.Fatalf("AOF off cmd = %v, want %v", got, wantCmdOff)
	}
	if vols := spec.ResolveVolumes(envAOFOff); len(vols) != 0 {
		t.Fatalf("AOF off volumes = %+v, want empty", vols)
	}
}
