package agent_test

import (
	"fmt"

	"github.com/flightctl/flightctl/internal/agent/device/systeminfo"
	"github.com/flightctl/flightctl/test/harness/e2e"
)

type capabilityFixtureState string

const (
	capabilityFixtureSupported  capabilityFixtureState = "true"
	capabilityFixtureFalse      capabilityFixtureState = "false"
	capabilityFixtureMissing    capabilityFixtureState = "missing"
	capabilityFixtureDropInName                        = "one-time-window-capability-test.conf"
)

// configureAgentCapabilityFixture makes the live VM agent report a selected
// capability state. The systemd drop-in follows the existing E2E pattern for
// test-only FLIGHTCTL_TEST_* environment overrides.
func configureAgentCapabilityFixture(harness *e2e.Harness, oneTimeWindows, timeZone capabilityFixtureState) error {
	if err := validateCapabilityFixtureState(oneTimeWindows); err != nil {
		return fmt.Errorf("one-time windows capability: %w", err)
	}
	if err := validateCapabilityFixtureState(timeZone); err != nil {
		return fmt.Errorf("per-window time zone capability: %w", err)
	}

	dropInContent := fmt.Sprintf(`[Service]
Environment="%s=%s"
Environment="%s=%s"
`, systeminfo.TestOneTimeWindowsEligibleEnv, oneTimeWindows,
		systeminfo.TestOneTimeWindowTimeZoneEligibleEnv, timeZone)
	if err := harness.CreateAgentDropIn(capabilityFixtureDropInName, dropInContent); err != nil {
		return err
	}
	if err := harness.VMDaemonReload(); err != nil {
		return err
	}
	if err := harness.RestartFlightCtlAgent(); err != nil {
		return err
	}

	return nil
}

func validateCapabilityFixtureState(state capabilityFixtureState) error {
	switch state {
	case capabilityFixtureSupported, capabilityFixtureFalse, capabilityFixtureMissing:
		return nil
	default:
		return fmt.Errorf("invalid state %q", state)
	}
}
