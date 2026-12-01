package zen

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lazyDatabases(t *testing.T, readCache *ReadCacheConfig) Engine {
	t.Helper()
	engine, err := NewEngineWithDatabases(EngineConfig{}, DatabaseConfig{
		Connections: map[string]DatabaseConnection{
			"sr": {URL: "mysql://nobody@127.0.0.1:1/none", Aliases: []string{"starrocks"}},
		},
		ReadCache: readCache,
	})
	require.NoError(t, err)
	return engine
}

func TestReadCache_FlushAndStats(t *testing.T) {
	maxBytes := uint64(1 << 20)
	engine := lazyDatabases(t, &ReadCacheConfig{MaxBytes: &maxBytes})
	defer engine.Dispose()
	cache, ok := engine.(ReadCache)
	require.True(t, ok, "the engine implements ReadCache")

	dropped, err := cache.FlushReadCache("starrocks")
	require.NoError(t, err)
	assert.Zero(t, dropped)
	_, err = cache.FlushReadCache("")
	require.NoError(t, err)

	stats, err := cache.ReadCacheStats()
	require.NoError(t, err)
	assert.Zero(t, stats.Entries)
	if DatabaseSupported {
		assert.Equal(t, maxBytes, stats.MaxBytes)
		_, err = cache.FlushReadCache("no-such-instance")
		assert.ErrorContains(t, err, `"no-such-instance" is not configured`)
	}
}

func TestReadCache_EngineWithoutDatabaseKeepsNothing(t *testing.T) {
	engine := NewEngine(EngineConfig{})
	defer engine.Dispose()
	cache := engine.(ReadCache)
	dropped, err := cache.FlushReadCache("")
	require.NoError(t, err)
	assert.Zero(t, dropped)
	stats, err := cache.ReadCacheStats()
	require.NoError(t, err)
	assert.Equal(t, ReadCacheStats{}, stats)
}

func TestReadCache_DisposedEngine(t *testing.T) {
	engine := lazyDatabases(t, nil)
	engine.Dispose()
	_, err := engine.(ReadCache).FlushReadCache("")
	assert.Error(t, err)
	_, err = engine.(ReadCache).ReadCacheStats()
	assert.Error(t, err)
}

// TestReadCache_KeptAcrossEvaluations needs a MySQL-protocol database: set
// MS_TEST_MYSQL_URL (the zen fork's ms-test containers).
func TestReadCache_KeptAcrossEvaluations(t *testing.T) {
	url := os.Getenv("MS_TEST_MYSQL_URL")
	if url == "" || !DatabaseSupported {
		t.Skip("set MS_TEST_MYSQL_URL on linux to run against a database")
	}
	engine, err := NewEngineWithDatabase(EngineConfig{}, url, DatabaseOptions{})
	require.NoError(t, err)
	defer engine.Dispose()

	graph := []byte(`{
	  "nodes": [
	    {"id": "in", "type": "inputNode", "name": "Request", "position": {"x": 0, "y": 0}},
	    {"id": "db", "type": "customNode", "name": "Rate", "position": {"x": 0, "y": 0},
	     "content": {"kind": "database", "config": {"query": "SELECT {{ n }} AS n", "outputPath": "r",
	                 "cache": {"ttlSeconds": 10}}}},
	    {"id": "out", "type": "outputNode", "name": "Response", "position": {"x": 0, "y": 0}}
	  ],
	  "edges": [
	    {"id": "e1", "sourceId": "in", "targetId": "db", "type": "edge"},
	    {"id": "e2", "sourceId": "db", "targetId": "out", "type": "edge"}
	  ]
	}`)
	decision, err := engine.CreateDecision(graph)
	require.NoError(t, err)
	defer decision.Dispose()

	status := func(n int) string {
		response, err := decision.EvaluateWithOpts(map[string]any{"n": n}, EvaluationOptions{Trace: true})
		require.NoError(t, err)
		var trace map[string]struct {
			TraceData struct {
				Cache struct {
					Status     string `json:"status"`
					TTLSeconds int    `json:"ttlSeconds"`
				} `json:"cache"`
			} `json:"traceData"`
		}
		require.NoError(t, json.Unmarshal(*response.Trace, &trace))
		assert.Equal(t, 30, trace["db"].TraceData.Cache.TTLSeconds, "a TTL under 30 s is raised to 30")
		return trace["db"].TraceData.Cache.Status
	}
	assert.Equal(t, "miss", status(1))
	assert.Equal(t, "hit", status(1))
	assert.Equal(t, "miss", status(2))

	stats, err := engine.(ReadCache).ReadCacheStats()
	require.NoError(t, err)
	assert.Equal(t, uint64(1), stats.Hits)
	assert.Equal(t, uint64(2), stats.Misses)
	assert.Equal(t, uint64(2), stats.Entries)

	dropped, err := engine.(ReadCache).FlushReadCache("")
	require.NoError(t, err)
	assert.Equal(t, 2, dropped)
	assert.Equal(t, "miss", status(1))
}
