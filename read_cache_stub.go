//go:build !(linux && (amd64 || arm64))

package zen

import "strings"

// FlushReadCache only checks its input and the engine state: the libzen_ffi of
// this platform has no database plug-in, so nothing is kept.
func (engine *engine) FlushReadCache(instance string) (int, error) {
	release, err := engine.acquire()
	if err != nil {
		return 0, err
	}
	defer release()

	if strings.IndexByte(instance, 0) >= 0 {
		return 0, containsNULError("database instance")
	}
	return 0, nil
}

// ReadCacheStats is all zero on this platform (see FlushReadCache).
func (engine *engine) ReadCacheStats() (ReadCacheStats, error) {
	release, err := engine.acquire()
	if err != nil {
		return ReadCacheStats{}, err
	}
	defer release()
	return ReadCacheStats{}, nil
}
