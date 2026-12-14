package systeminfo

import (
	"context"
	"testing"

	"github.com/flightctl/flightctl/api/core/v1beta1"
	"github.com/flightctl/flightctl/internal/agent/device/fileio"
	"github.com/flightctl/flightctl/pkg/executer"
	"github.com/flightctl/flightctl/pkg/log"
	"github.com/stretchr/testify/require"
)

func TestCapabilityOverrides(t *testing.T) {
	tests := []struct {
		name             string
		oneTimeWindows   string
		timeZone         string
		expectedOneTime  *bool
		expectedTimeZone *bool
	}{
		{
			name:             "When both capabilities are supported it should report true",
			oneTimeWindows:   "true",
			timeZone:         "true",
			expectedOneTime:  boolPointer(true),
			expectedTimeZone: boolPointer(true),
		},
		{
			name:             "When one-time windows are missing it should omit that capability",
			oneTimeWindows:   "missing",
			timeZone:         "true",
			expectedOneTime:  nil,
			expectedTimeZone: boolPointer(true),
		},
		{
			name:             "When per-window time zones are unsupported it should report false",
			oneTimeWindows:   "true",
			timeZone:         "false",
			expectedOneTime:  boolPointer(true),
			expectedTimeZone: boolPointer(false),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(TestOneTimeWindowsEligibleEnv, tt.oneTimeWindows)
			t.Setenv(TestOneTimeWindowTimeZoneEligibleEnv, tt.timeZone)

			manager := NewManager(
				log.NewPrefixLogger("test"),
				executer.NewCommonExecuter(),
				fileio.NewReadWriter(fileio.NewReader(), fileio.NewWriter()),
				t.TempDir(),
				nil,
				nil,
				0,
				0,
			)
			deviceStatus := &v1beta1.DeviceStatus{}
			require.NoError(t, manager.Status(context.Background(), deviceStatus))
			require.NotNil(t, deviceStatus.Capabilities)
			require.Equal(t, tt.expectedOneTime, deviceStatus.Capabilities.OneTimeWindowsEligible)
			require.Equal(t, tt.expectedTimeZone, deviceStatus.Capabilities.OneTimeWindowTimeZoneEligible)
		})
	}
}
