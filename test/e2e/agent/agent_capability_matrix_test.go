package agent_test

import (
	"net/http"
	"time"

	"github.com/flightctl/flightctl/api/core/v1beta1"
	"github.com/flightctl/flightctl/test/harness/e2e"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	capabilityMatrixFleetLabel = "one-time-windows-capability-matrix"
	capabilityMatrixVMBase     = 2000
)

var _ = Describe("One-time maintenance window capability compatibility", Label("agent-one-time-window-capabilities"), func() {
	It("When a fleet contains every capability state it should render one-time schedules only for eligible devices", Label("agent", "slow"), func() {
		harness := e2e.GetWorkerHarness()
		fleetName := "one-time-capability-matrix-" + harness.GetTestIDFromContext()

		By("enrolling the supported device on the worker VM")
		supportedDeviceID, _ := harness.EnrollAndWaitForOnlineStatus(map[string]string{
			capabilityMatrixFleetLabel: fleetName,
		})

		extraHarnesses := make([]*e2e.Harness, 0, 3)
		fixtureDeviceIDs := make(map[string]string, 3)
		DeferCleanup(func() {
			for _, extraHarness := range extraHarnesses {
				Expect(extraHarness.CleanUpAllTestResources()).To(Succeed())
			}
		})

		By("enrolling three additional devices for false, missing, and unknown capability fixtures")
		for index, fixtureName := range []string{"false", "missing", "unknown"} {
			extraHarness, err := e2e.NewTestHarnessWithFreshVMFromPool(e2e.GetWorkerContext(), capabilityMatrixVMBase+index)
			Expect(err).NotTo(HaveOccurred())
			extraHarness.SetTestContext(harness.GetTestContext())

			deviceID, _ := extraHarness.EnrollAndWaitForOnlineStatus(map[string]string{
				capabilityMatrixFleetLabel: fleetName,
			})
			Expect(extraHarness.StopFlightCtlAgent()).To(Succeed())
			extraHarnesses = append(extraHarnesses, extraHarness)
			fixtureDeviceIDs[fixtureName] = deviceID
		}

		By("installing explicit capability fixtures through the device status API")
		setDeviceCapabilities(harness, supportedDeviceID, &v1beta1.DeviceCapabilities{
			OneTimeWindowsEligible:        boolPtr(true),
			OneTimeWindowTimeZoneEligible: boolPtr(true),
		})
		setDeviceCapabilities(harness, fixtureDeviceIDs["false"], &v1beta1.DeviceCapabilities{
			OneTimeWindowsEligible:        boolPtr(false),
			OneTimeWindowTimeZoneEligible: boolPtr(true),
		})
		setDeviceCapabilities(harness, fixtureDeviceIDs["missing"], nil)
		setDeviceCapabilities(harness, fixtureDeviceIDs["unknown"], &v1beta1.DeviceCapabilities{})

		timeZone := v1beta1.TimeZone("UTC")
		window := oneTimeWindowAt(time.Now().UTC().AddDate(0, 0, 1), "1h", nil)
		oneTimePolicy := &v1beta1.DeviceUpdatePolicySpec{
			DownloadSchedule: &v1beta1.UpdateSchedule{
				TimeZone:       &timeZone,
				OneTimeWindows: &[]v1beta1.OneTimeWindow{window},
			},
			UpdateSchedule: &v1beta1.UpdateSchedule{
				TimeZone:       &timeZone,
				OneTimeWindows: &[]v1beta1.OneTimeWindow{window},
			},
		}
		fleetSelector := v1beta1.LabelSelector{MatchLabels: &map[string]string{
			capabilityMatrixFleetLabel: fleetName,
		}}

		By("applying a fleet policy containing one-time windows")
		Expect(harness.CreateOrUpdateTestFleet(fleetName, fleetSelector, v1beta1.DeviceSpec{
			UpdatePolicy: oneTimePolicy,
		})).To(Succeed())

		By("allowing only the supported device to consume one-time windows")
		assertOneTimeWindowCompatibility(harness, supportedDeviceID, true, window)
		for _, fixtureName := range []string{"false", "missing", "unknown"} {
			assertOneTimeWindowCompatibility(harness, fixtureDeviceIDs[fixtureName], false, window)
		}

		recurringAt := v1beta1.CronExpression("0 3 * * 1")
		recurringGrace := v1beta1.Duration("1h")
		combinedPolicy := &v1beta1.DeviceUpdatePolicySpec{
			DownloadSchedule: &v1beta1.UpdateSchedule{
				At:                 recurringAt,
				StartGraceDuration: recurringGrace,
				TimeZone:           &timeZone,
				OneTimeWindows:     &[]v1beta1.OneTimeWindow{window},
			},
			UpdateSchedule: &v1beta1.UpdateSchedule{
				At:                 recurringAt,
				StartGraceDuration: recurringGrace,
				TimeZone:           &timeZone,
				OneTimeWindows:     &[]v1beta1.OneTimeWindow{window},
			},
		}

		By("combining recurring and one-time windows in the same fleet policy")
		Expect(harness.CreateOrUpdateTestFleet(fleetName, fleetSelector, v1beta1.DeviceSpec{
			UpdatePolicy: combinedPolicy,
		})).To(Succeed())
		assertOneTimeWindowCompatibility(harness, supportedDeviceID, true, window)
		for _, fixtureName := range []string{"false", "missing", "unknown"} {
			assertOneTimeWindowCompatibility(harness, fixtureDeviceIDs[fixtureName], false, window)
		}
		assertCombinedFleetRendering(harness, supportedDeviceID, fixtureDeviceIDs, recurringAt)
		assertPartiallyBlockedFleetStatus(harness, fleetName)

		By("removing one-time windows from the fleet policy")
		recurringPolicy := &v1beta1.DeviceUpdatePolicySpec{
			DownloadSchedule: &v1beta1.UpdateSchedule{TimeZone: &timeZone, At: recurringAt},
			UpdateSchedule:   &v1beta1.UpdateSchedule{TimeZone: &timeZone, At: recurringAt},
		}
		Expect(harness.CreateOrUpdateTestFleet(fleetName, fleetSelector, v1beta1.DeviceSpec{
			UpdatePolicy: recurringPolicy,
		})).To(Succeed())

		By("ensuring the recurring-only policy is rendered for every capability state")
		allDeviceIDs := []string{supportedDeviceID, fixtureDeviceIDs["false"], fixtureDeviceIDs["missing"], fixtureDeviceIDs["unknown"]}
		for _, deviceID := range allDeviceIDs {
			harness.WaitForDeviceContents(deviceID, "recurring-only policy should clear one-time compatibility blocking", func(device *v1beta1.Device) bool {
				if device == nil || device.Status == nil {
					return false
				}
				condition := v1beta1.FindStatusCondition(device.Status.Conditions, v1beta1.ConditionTypeDeviceOneTimeWindowsCompatible)
				return condition == nil || condition.Status != v1beta1.ConditionStatusFalse
			}, TIMEOUT)

			rendered := getRenderedDevice(harness, deviceID)
			Expect(rendered.Spec).NotTo(BeNil())
			Expect(rendered.Spec.UpdatePolicy).NotTo(BeNil())
			Expect(rendered.Spec.UpdatePolicy.DownloadSchedule).NotTo(BeNil())
			Expect(rendered.Spec.UpdatePolicy.DownloadSchedule.At).To(Equal(recurringAt))
			Expect(rendered.Spec.UpdatePolicy.DownloadSchedule.OneTimeWindows).To(BeNil())
		}
	})
})

func setDeviceCapabilities(harness *e2e.Harness, deviceID string, capabilities *v1beta1.DeviceCapabilities) {
	device, err := harness.GetDevice(deviceID)
	Expect(err).NotTo(HaveOccurred())
	Expect(device.Status).NotTo(BeNil())
	device.Status.Capabilities = capabilities

	response, err := harness.Client.ReplaceDeviceStatusWithResponse(harness.Context, deviceID, *device)
	Expect(err).NotTo(HaveOccurred())
	Expect(response.StatusCode()).To(Equal(http.StatusOK), string(response.Body))
}

func assertOneTimeWindowCompatibility(harness *e2e.Harness, deviceID string, supported bool, expectedWindow v1beta1.OneTimeWindow) {
	harness.WaitForDeviceContents(deviceID, "one-time-window compatibility condition", func(device *v1beta1.Device) bool {
		if device == nil || device.Status == nil {
			return false
		}
		condition := v1beta1.FindStatusCondition(device.Status.Conditions, v1beta1.ConditionTypeDeviceOneTimeWindowsCompatible)
		if supported {
			return condition == nil || condition.Status != v1beta1.ConditionStatusFalse
		}
		return condition != nil &&
			condition.Status == v1beta1.ConditionStatusFalse &&
			condition.Reason == v1beta1.OneTimeWindowsUnsupportedReason
	}, TIMEOUT)

	rendered := getRenderedDevice(harness, deviceID)
	Expect(rendered.Spec).NotTo(BeNil())
	Expect(rendered.Spec.UpdatePolicy).NotTo(BeNil())
	Expect(rendered.Spec.UpdatePolicy.DownloadSchedule).NotTo(BeNil())
	if supported {
		Expect(rendered.Spec.UpdatePolicy.DownloadSchedule.OneTimeWindows).NotTo(BeNil())
		Expect(*rendered.Spec.UpdatePolicy.DownloadSchedule.OneTimeWindows).To(ConsistOf(expectedWindow))
	} else {
		Expect(rendered.Spec.UpdatePolicy.DownloadSchedule.OneTimeWindows).To(BeNil())
	}
}

func assertCombinedFleetRendering(harness *e2e.Harness, supportedDeviceID string, fixtureDeviceIDs map[string]string, recurringAt v1beta1.CronExpression) {
	deviceIDs := append([]string{supportedDeviceID}, fixtureDeviceIDs["false"], fixtureDeviceIDs["missing"], fixtureDeviceIDs["unknown"])
	for _, deviceID := range deviceIDs {
		rendered := getRenderedDevice(harness, deviceID)
		Expect(rendered.Spec).NotTo(BeNil())
		Expect(rendered.Spec.UpdatePolicy).NotTo(BeNil())
		Expect(rendered.Spec.UpdatePolicy.DownloadSchedule).NotTo(BeNil())
		Expect(rendered.Spec.UpdatePolicy.DownloadSchedule.At).To(Equal(recurringAt))
	}
}

func assertPartiallyBlockedFleetStatus(harness *e2e.Harness, fleetName string) {
	addDevicesSummary := true
	params := &v1beta1.GetFleetParams{AddDevicesSummary: &addDevicesSummary}
	Eventually(func() bool {
		response, err := harness.Client.GetFleetWithResponse(harness.Context, fleetName, params)
		if err != nil || response == nil || response.JSON200 == nil || response.JSON200.Status == nil || response.JSON200.Status.DevicesSummary == nil {
			return false
		}
		summary := response.JSON200.Status.DevicesSummary
		return summary.Total == 4 && summary.UpdateStatus[string(v1beta1.DeviceUpdatedStatusOutOfDate)] >= 3
	}, TIMEOUT, POLLING).Should(BeTrue(), "fleet aggregate status should report at least the three incompatible devices as out of date")
}

func getRenderedDevice(harness *e2e.Harness, deviceID string) *v1beta1.Device {
	var rendered *v1beta1.Device
	Eventually(func() bool {
		response, err := harness.Client.GetRenderedDeviceWithResponse(harness.Context, deviceID, nil)
		if err != nil || response == nil || response.JSON200 == nil {
			return false
		}
		rendered = response.JSON200
		return true
	}, TIMEOUT, POLLING).Should(BeTrue(), "rendered device %s should be available", deviceID)
	return rendered
}

func boolPtr(value bool) *bool {
	return &value
}
