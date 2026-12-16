//go:build !windows

package fix

// Only Windows keeps per-user environment variables in one place that new apps read.
func setUserEnv(map[string]string) (map[string]*string, bool, error) { return nil, false, nil }
func restoreUserEnv(map[string]*string) error                        { return nil }
