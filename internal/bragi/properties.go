package bragi

import (
	"fmt"
	"strconv"
	"strings"
)

// Property identifies a device property.
type Property uint16

// Property IDs used by headsets and their receivers.
const (
	PropBrightness                     Property = 0x0002
	PropOperatingMode                  Property = 0x0003
	PropPowerSavingModeEnabled         Property = 0x000b
	PropAutomaticSleepEnabled          Property = 0x000d
	PropAutomaticSleepTimeout          Property = 0x000e // milliseconds
	PropBatteryChargeLevel             Property = 0x000f // tenths of a percent
	PropBatteryStatus                  Property = 0x0010
	PropUsbVid                         Property = 0x0011
	PropUsbPid                         Property = 0x0012
	PropFirmwareVersion                Property = 0x0013
	PropBootloaderVersion              Property = 0x0014
	PropSecondaryChipFirmwareVersion   Property = 0x0015
	PropSecondaryChipBootloaderVersion Property = 0x0016
	PropWirelessModeSwitchPosition     Property = 0x0035
	PropConnectedSubdevicesBitmap      Property = 0x0036
	PropConnectionMode                 Property = 0x003a
	PropIdleTime                       Property = 0x0040
	PropBrightnessLevelIndex           Property = 0x0044
	PropSidetoneMuted                  Property = 0x0046
	PropSidetoneLevel                  Property = 0x0047 // tenths of a percent
	PropExternalPowerSourcePresent     Property = 0x0048
	PropActiveHardwareProfileIndex     Property = 0x006e
	PropMicrophoneMuted                Property = 0x008e
	PropMicrophoneLevel                Property = 0x008f
	PropBluetoothOperatingMode         Property = 0x0090
	PropBluetoothConnectionEnabled     Property = 0x0093
	PropBluetoothMicrophoneLevel       Property = 0x00a3
	PropMicrophoneMuteSwitchPosition   Property = 0x00a6
	PropPairingState                   Property = 0x00b3
	PropActiveEqualizerPresetIndex     Property = 0x00c8
	PropActiveNoiseCancellationMode    Property = 0x00d1
	PropLeftEarcupRingFunction         Property = 0x00d2
	PropRightEarcupRingFunction        Property = 0x00d3
	PropMicrophoneUnmutedIndication    Property = 0x00d4
	PropLeftEarcupRingFunctionEnabled  Property = 0x00f6
	PropRightEarcupRingFunctionEnabled Property = 0x00f7
	PropLeftEarcupRingRotation         Property = 0x00f8
	PropRightEarcupRingRotation        Property = 0x00f9
	PropBragiProtocolVersion           Property = 0x0105
)

// Values of PropOperatingMode.
const (
	ModeSelfOperated   uint32 = 1
	ModeHostControlled uint32 = 2
	ModeSleep          uint32 = 4
)

// Values of PropBatteryStatus.
const (
	BatteryNotInstalled uint32 = 0
	BatteryCharging     uint32 = 1
	BatteryDraining     uint32 = 2
	BatteryNotUsed      uint32 = 3
)

// Values of PropActiveNoiseCancellationMode.
const (
	NoiseCancellationOff          uint32 = 0
	NoiseCancellationOn           uint32 = 1
	NoiseCancellationTransparency uint32 = 2
)

// Values of PropMicrophoneUnmutedIndication.
const (
	MicIndicationDisabled   uint32 = 0
	MicIndicationContinuous uint32 = 2
)

var propertyNames = map[Property]string{
	PropBrightness:                     "Brightness",
	PropOperatingMode:                  "OperatingMode",
	PropPowerSavingModeEnabled:         "PowerSavingModeEnabled",
	PropAutomaticSleepEnabled:          "AutomaticSleepEnabled",
	PropAutomaticSleepTimeout:          "AutomaticSleepTimeout",
	PropBatteryChargeLevel:             "BatteryChargeLevel",
	PropBatteryStatus:                  "BatteryStatus",
	PropUsbVid:                         "UsbVid",
	PropUsbPid:                         "UsbPid",
	PropFirmwareVersion:                "FirmwareVersion",
	PropBootloaderVersion:              "BootloaderVersion",
	PropSecondaryChipFirmwareVersion:   "SecondaryChipFirmwareVersion",
	PropSecondaryChipBootloaderVersion: "SecondaryChipBootloaderVersion",
	PropWirelessModeSwitchPosition:     "WirelessModeSwitchPosition",
	PropConnectedSubdevicesBitmap:      "ConnectedSubdevicesBitmap",
	PropConnectionMode:                 "ConnectionMode",
	PropIdleTime:                       "IdleTime",
	PropBrightnessLevelIndex:           "BrightnessLevelIndex",
	PropSidetoneMuted:                  "SidetoneMuted",
	PropSidetoneLevel:                  "SidetoneLevel",
	PropExternalPowerSourcePresent:     "ExternalPowerSourcePresent",
	PropActiveHardwareProfileIndex:     "ActiveHardwareProfileIndex",
	PropMicrophoneMuted:                "MicrophoneMuted",
	PropMicrophoneLevel:                "MicrophoneLevel",
	PropBluetoothOperatingMode:         "BluetoothOperatingMode",
	PropBluetoothConnectionEnabled:     "BluetoothConnectionEnabled",
	PropBluetoothMicrophoneLevel:       "BluetoothMicrophoneLevel",
	PropMicrophoneMuteSwitchPosition:   "MicrophoneMuteSwitchPosition",
	PropPairingState:                   "PairingState",
	PropActiveEqualizerPresetIndex:     "ActiveEqualizerPresetIndex",
	PropActiveNoiseCancellationMode:    "ActiveNoiseCancellationMode",
	PropLeftEarcupRingFunction:         "LeftEarcupRingFunction",
	PropRightEarcupRingFunction:        "RightEarcupRingFunction",
	PropMicrophoneUnmutedIndication:    "MicrophoneUnmutedIndication",
	PropLeftEarcupRingFunctionEnabled:  "LeftEarcupRingFunctionEnabled",
	PropRightEarcupRingFunctionEnabled: "RightEarcupRingFunctionEnabled",
	PropLeftEarcupRingRotation:         "LeftEarcupRingRotation",
	PropRightEarcupRingRotation:        "RightEarcupRingRotation",
	PropBragiProtocolVersion:           "BragiProtocolVersion",
}

func (p Property) String() string {
	if name, ok := propertyNames[p]; ok {
		return name
	}
	return fmt.Sprintf("Property(%#04x)", uint16(p))
}

// ParseProperty parses a property name (case-insensitive) or number (decimal or 0x-prefixed hexadecimal).
func ParseProperty(s string) (Property, error) {
	for p, name := range propertyNames {
		if strings.EqualFold(name, s) {
			return p, nil
		}
	}
	n, err := strconv.ParseUint(s, 0, 16)
	if err != nil {
		return 0, fmt.Errorf("unknown property %q", s)
	}
	return Property(n), nil
}
