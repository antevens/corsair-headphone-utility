package headset

// Feature is a setting a headset model exposes over HID.
type Feature uint16

const (
	FeatureSidetone Feature = 1 << iota
	FeatureNoiseCancelling
	FeatureMicIndicator
	FeatureSleepTimer
	FeatureLighting
)

// Model describes a headset and the USB product IDs it appears under.
type Model struct {
	Name         string
	HeadsetPID   uint16   // headset connected by USB cable
	ReceiverPIDs []uint16 // wireless receivers for this model
	Features     Feature
	LEDs         int // lighting zones
	ProfileSlots int // fixed hardware profile slots, starting at bragi.FileStoredProfile1
}

// Has reports whether the model supports f.
func (m *Model) Has(f Feature) bool {
	return m.Features&f == f
}

// FeatureLighting needs a hardware profile to store the lighting in.
const (
	common      = FeatureSidetone | FeatureSleepTimer
	profiled    = common | FeatureLighting
	virtuosoMax = profiled | FeatureNoiseCancelling | FeatureMicIndicator
)

// Models lists the Bragi headsets known to iCUE.
var Models = []Model{
	{"VIRTUOSO", 0x0a41, []uint16{0x0a4a, 0x0a42}, common, 3, 0},
	{"VIRTUOSO", 0x0a43, []uint16{0x0a4c, 0x0a44}, common, 3, 0},
	{"VIRTUOSO", 0x0a5a, []uint16{0x0a67, 0x0a5c}, common, 3, 0},
	{"VIRTUOSO SE", 0x0a3d, []uint16{0x0a46, 0x0a3e}, common, 3, 0},
	{"VIRTUOSO SE", 0x0a3f, []uint16{0x0a48, 0x0a40}, common, 3, 0},
	{"VIRTUOSO XT", 0x0a62, []uint16{0x0a64}, common, 3, 0},
	{"VIRTUOSO XT", 0x0a76, []uint16{0x0a78}, common, 3, 0},
	{"VIRTUOSO MAX WIRELESS", 0x2a00, []uint16{0x2a02}, virtuosoMax, 6, 1},
	{"VIRTUOSO MAX WIRELESS FOR XBOX", 0x2a01, []uint16{0x2a03}, virtuosoMax, 6, 1},
	{"HS55 WIRELESS", 0x0a8e, []uint16{0x0a8f}, common, 0, 0},
	{"HS55 WIRELESS CORE", 0x0a94, []uint16{0x0a95}, 0, 0, 0},
	{"HS65 WIRELESS", 0x0a91, []uint16{0x0a92}, common, 0, 0},
	{"HS80", 0x0a69, []uint16{0x0a6b}, common, 3, 0},
	{"HS80", 0x0a71, []uint16{0x0a73}, common, 3, 0},
	{"HS80 MAX WIRELESS", 0x0a96, []uint16{0x0a97}, common, 2, 0},
	{"HS80 MAX WIRELESS FOR XBOX", 0x2a0b, []uint16{0x2a0c}, common, 2, 0},
	{"HS80 MAX WIRELESS SS", 0x2a0e, []uint16{0x2a0f}, common, 2, 0},
	{"HS80 V2 MAX WIRELESS", 0x2a1b, []uint16{0x2a1a}, common, 2, 0},
	{"VOID WIRELESS V2", 0x2a09, []uint16{0x2a08}, profiled, 6, 1},
	{"VOID MAX WIRELESS", 0x2a10, []uint16{0x2a12}, profiled, 6, 1},
	{"VOID MAX WIRELESS FOR XBOX", 0x2a07, []uint16{0x2a05}, profiled, 6, 1},
}

// Lookup returns the model using a USB product ID and whether that ID is a receiver.
func Lookup(pid uint16) (model *Model, receiver bool, ok bool) {
	for i := range Models {
		m := &Models[i]
		if m.HeadsetPID == pid {
			return m, false, true
		}
		for _, r := range m.ReceiverPIDs {
			if r == pid {
				return m, true, true
			}
		}
	}
	return nil, false, false
}
