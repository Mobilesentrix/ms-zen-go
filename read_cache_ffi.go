//go:build linux && (amd64 || arm64)

package zen

// #include <stdlib.h>
// #include "zen_engine.h"
import "C"
import (
	"encoding/json"
	"fmt"
	"unsafe"
)

// FlushReadCache drops the read cache's kept answers of instance (connection
// name or alias), or every kept answer when instance is empty. An engine
// without the database plug-in keeps nothing. Safe while other goroutines
// evaluate.
func (engine *engine) FlushReadCache(instance string) (int, error) {
	release, err := engine.acquire()
	if err != nil {
		return 0, err
	}
	defer release()

	var cInstance *C.char
	if instance != "" {
		cInstance, err = cString("database instance", instance)
		if err != nil {
			return 0, err
		}
		defer C.free(unsafe.Pointer(cInstance))
	}
	var dropped C.uint64_t
	status := C.zen_engine_flush_read_cache(engine.enginePtr, cInstance, &dropped)
	if status != 0 {
		if instance != "" && ErrorCode(status) == ErrorCodeInvalidArgument {
			return 0, fmt.Errorf("zen-engine: flush read cache: database instance %q is not configured", instance)
		}
		return 0, cacheCallError("flush read cache", status)
	}
	return int(dropped), nil
}

// ReadCacheStats reports the read cache's size and counters; all zero for an
// engine without the database plug-in.
func (engine *engine) ReadCacheStats() (ReadCacheStats, error) {
	release, err := engine.acquire()
	if err != nil {
		return ReadCacheStats{}, err
	}
	defer release()

	cStats := C.zen_engine_read_cache_stats(engine.enginePtr)
	if cStats == nil {
		return ReadCacheStats{}, nil
	}
	defer C.free(unsafe.Pointer(cStats))
	var stats ReadCacheStats
	if err := json.Unmarshal([]byte(C.GoString(cStats)), &stats); err != nil {
		return ReadCacheStats{}, fmt.Errorf("zen-engine: decode read cache stats: %w", err)
	}
	return stats, nil
}
