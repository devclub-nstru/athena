package workload

import "testing"

func TestWouldCreateCycle(t *testing.T) {
	edges := map[string][]string{
		"api":    {"redis"},
		"worker": {"postgres"},
	}

	if !WouldCreateCycle(edges, "api", []string{"api"}) {
		t.Fatal("expected self-loop to be detected as cycle")
	}
	if !WouldCreateCycle(edges, "redis", []string{"api"}) {
		t.Fatal("expected direct cycle redis->api->redis to be detected")
	}
	if !WouldCreateCycle(map[string][]string{"a": {"b"}, "b": {"c"}}, "c", []string{"a"}) {
		t.Fatal("expected transitive cycle c->a->b->c to be detected")
	}
	if WouldCreateCycle(edges, "api", []string{"postgres"}) {
		t.Fatal("expected valid DAG edge api->postgres to be allowed")
	}
}
