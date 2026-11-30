package cli

import (
	"os"
	"testing"
)

// TestMain keeps the tests from the settings file of the one running
// them (rules.FindConf): its folder of settings is an empty one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lexington-config-")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
