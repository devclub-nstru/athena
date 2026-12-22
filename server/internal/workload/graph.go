package workload

// WouldCreateCycle reports whether setting workloadID's dependencies to
// newDeps would introduce a cycle in the directed dependency graph.
// edges maps workloadID -> slice of depends_on IDs.
func WouldCreateCycle(edges map[string][]string, workloadID string, newDeps []string) bool {
	visited := make(map[string]bool)
	var dfs func(id string) bool
	dfs = func(id string) bool {
		if id == workloadID {
			return true
		}
		if visited[id] {
			return false
		}
		visited[id] = true
		for _, dep := range edges[id] {
			if dfs(dep) {
				return true
			}
		}
		return false
	}

	for _, dep := range newDeps {
		if dfs(dep) {
			return true
		}
	}
	return false
}
