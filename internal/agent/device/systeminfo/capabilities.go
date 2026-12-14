package systeminfo

import (
	"os"
	"strings"

	"github.com/flightctl/flightctl/pkg/log"
)

const (
	// TestOneTimeWindowsEligibleEnv overrides the one-time-window capability for
	// test fixtures. Supported values are true, false, and missing.
	TestOneTimeWindowsEligibleEnv = "FLIGHTCTL_TEST_ONE_TIME_WINDOWS_ELIGIBLE"
	// TestOneTimeWindowTimeZoneEligibleEnv overrides the per-window time zone
	// capability for test fixtures. Supported values are true, false, and missing.
	TestOneTimeWindowTimeZoneEligibleEnv = "FLIGHTCTL_TEST_ONE_TIME_WINDOW_TIME_ZONE_ELIGIBLE"
)

type capabilityOverride struct {
	configured bool
	value      *bool
}

type capabilityOverrides struct {
	oneTimeWindowsEligible        capabilityOverride
	oneTimeWindowTimeZoneEligible capabilityOverride
}

func newCapabilityOverrides(log *log.PrefixLogger) capabilityOverrides {
	return capabilityOverrides{
		oneTimeWindowsEligible: parseCapabilityOverride(log, TestOneTimeWindowsEligibleEnv),
		oneTimeWindowTimeZoneEligible: parseCapabilityOverride(
			log,
			TestOneTimeWindowTimeZoneEligibleEnv,
		),
	}
}

func parseCapabilityOverride(log *log.PrefixLogger, envKey string) capabilityOverride {
	value, ok := os.LookupEnv(envKey)
	if !ok {
		return capabilityOverride{}
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true":
		return capabilityOverride{configured: true, value: boolPointer(true)}
	case "false":
		return capabilityOverride{configured: true, value: boolPointer(false)}
	case "missing":
		return capabilityOverride{configured: true}
	default:
		log.Warnf("Ignoring invalid capability fixture value %q for %s; expected true, false, or missing", value, envKey)
		return capabilityOverride{}
	}
}

func boolPointer(value bool) *bool {
	return &value
}
