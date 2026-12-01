// Package calibration models the analog and encoder calibration profile that Blue Pill
// Inside panels expose over Raw Panel as `_calibrationProfile=` and
// `_defaultCalibrationProfile=`, and accept back as `SetCalibrationProfile=`.
//
// The profile travels the wire as an opaque JSON string - ibeam_rawpanel.CalibrationProfile
// carries a single Json field - so every program that wants to read or edit it has had to
// re-declare the same struct. This package is that declaration. It is deliberately kept
// free of dependencies, including on ibeam_rawpanel, so a program can model a calibration
// profile without pulling in the graphics and protobuf dependencies of the root
// rawpanellib package.
package calibration

import "encoding/json"

// Profile is a whole panel's calibration: one entry per calibratable hardware component.
// It maps directly to the JSON array the panel sends and accepts - there is no enclosing
// object.
type Profile []HWC

// HWC is the calibration of a single hardware component.
//
// This must model every field the panel sends. A profile is typically read from the
// device, edited in part and written straight back, so any unmodelled field is silently
// dropped on save. Add new fields here rather than in a caller-local copy.
//
// Do not embed a mutex or any other lock-bearing field in this type or in HWCConfig.
// Unlike topology.Topology these are copied by value while editing a profile, so a lock
// would make go vet's copylocks check fail in every consumer.
type HWC struct {
	HWCid            int32     `json:"HWCid"`
	AnalogKey        string    `json:"AnalogKey,omitempty"`        // set on analog components, e.g. "av1"
	EncoderDriverKey string    `json:"EncoderDriverKey,omitempty"` // set on encoders, e.g. "enc3"
	IOKey            string    `json:"IOKey,omitempty"`            // set on IO components with a calibration, e.g. the "Jog" wheel
	Config           HWCConfig `json:"Config"`
}

// HWCConfig holds the tunable values. Every numeric field is a pointer because which
// parameters apply is component- and panel-specific: nil means the panel did not report
// that parameter, and it must stay absent when the profile is written back. Editors also
// use nil to decide which controls to offer at all.
//
// The field order is the order the panel itself uses, and encoding/json emits keys in
// declaration order, so keeping it means a profile read from a panel and written straight
// back is byte-identical.
type HWCConfig struct {
	Type           string `json:"Type,omitempty"`    // "Absolute" or "Relative"
	Comment        string `json:"Comment,omitempty"` // human label from the panel, e.g. "Fader"
	CenterPoint    *int32 `json:"CenterPoint,omitempty"`
	Deadzone       *int32 `json:"Deadzone,omitempty"`
	End            *int32 `json:"End,omitempty"`
	Start          *int32 `json:"Start,omitempty"`
	Tolerance      *int32 `json:"Tolerance,omitempty"`
	Hysteresis     *int32 `json:"Hysteresis,omitempty"`     // shows up on the XC8 BPI panels
	KineticTimeout *int32 `json:"KineticTimeout,omitempty"` // shows up on the XC8 BPI panels
	TicksPerPulse  *int32 `json:"TicksPerPulse,omitempty"`  // encoders only

	// Motorized jog wheel (JogWheelV2, IOKey entries). The wheel's own flash holds
	// these; the hardware manager reports them live and writes them on save.
	UserRangeDeg *int32   `json:"UserRangeDeg,omitempty"` // signed travel of the user range in degrees, 0 = default range
	SnapPoints   *[]int32 `json:"SnapPoints,omitempty"`   // snap point output values 0..1000, ascending

	// Transient fields. JogLive is a live readout on the way out and is never
	// stored. JogAction makes a profile a command (range capture and so on), see
	// the hardware manager; it is never stored either.
	JogLive   *JogLive `json:"JogLive,omitempty"`
	JogAction string   `json:"JogAction,omitempty"`
	// Jog wheel mode settings (Tune): {"<register>": value}. Stored in the profile
	// and written to the wheel at start (it keeps them in RAM only); with JogAction
	// ReadParams / SetParams it names the registers to read or write live.
	ModeParams map[string]float64 `json:"ModeParams,omitempty"`
}

// JogLive is the live state of a jog wheel's user setup, as the hardware manager
// reads it from the wheel.
type JogLive struct {
	FirmwareVersion int32    `json:"FirmwareVersion"`
	Supported       bool     `json:"Supported"`            // firmware has the user range / snap point registers
	Mode            int32    `json:"Mode"`                 // current haptic mode of the wheel
	Override        bool     `json:"Override"`             // the calibrator holds the wheel's mode
	Capturing       *bool    `json:"Capturing,omitempty"`  // between RangeStart and RangeStop
	CaptureDeg      *float64 `json:"CaptureDeg,omitempty"` // signed travel since RangeStart
	LastError       *int32   `json:"LastError,omitempty"`  // firmware error code of the last command, 0 = ok
	SnapsDirty      *bool    `json:"SnapsDirty,omitempty"`
	SnapOwnRangeDeg *float64 `json:"SnapOwnRangeDeg,omitempty"` // snap mode's own range, 0 = follows the user range
	SnapRangeDeg    *float64 `json:"SnapRangeDeg,omitempty"`    // range the snap points are placed on
	SnapMarginDeg   *float64 `json:"SnapMarginDeg,omitempty"`   // closest a snap point may be to 0 or 1000
	SnapSpacingDeg  *float64 `json:"SnapSpacingDeg,omitempty"`  // closest two snap points may be
	Generation      *int32   `json:"Generation,omitempty"`      // bumped on every save in the wheel
	ZeroValid       *bool    `json:"ZeroValid,omitempty"`       // a basic zero (modes 10-14) is stored
	// Other Raw Panel clients (Reactor, TCP clients) besides the one asking. They can
	// disturb a calibration; Isolate disconnects them for a while.
	OtherClients     []string `json:"OtherClients,omitempty"`
	Isolated         bool     `json:"Isolated,omitempty"`         // some client holds the panel to itself
	IsolatedBySelf   bool     `json:"IsolatedBySelf,omitempty"`   // ... and it is the one asking
	IsolationLeftSec int32    `json:"IsolationLeftSec,omitempty"` // until it ends unless refreshed
	// How motion maps to turning in the current mode, for drawing it.
	PulsesPerTurn *int32   `json:"PulsesPerTurn,omitempty"` // pulse modes (0-6): detents per turn
	ShuttleMaxDeg *float64 `json:"ShuttleMaxDeg,omitempty"` // shuttle (9): angle of full speed
	KnobDeg       *float64 `json:"KnobDeg,omitempty"`       // knob angle from the first LED (FW 12+, needs a basic zero)
	// Shuttle home (FW 17+): where entering shuttle turns the knob, from the first LED
	// (-1 = none), and whether that is switched on (runtime switch, mode setting 171).
	ShuttleHomeDeg *float64 `json:"ShuttleHomeDeg,omitempty"`
	ShuttleHomeOn  *bool    `json:"ShuttleHomeOn,omitempty"`
	// Volume modes (10-16): the position now, 0..1000. Events miss moves made by a
	// host target (they are not echoed to the host), this does not.
	Position *int32 `json:"Position,omitempty"`
	// Mode settings read or written by the ReadParams / SetParams action just run.
	Params map[string]float64 `json:"Params,omitempty"`
	// The cogging map of modes 22/23 (FW 0x16+), measured by the wheel itself
	// (JogAction CogStart / CogCancel / CogSave / CogErase).
	Cog *JogCog `json:"Cog,omitempty"`
}

// JogCog is the state of a jog wheel's cogging map (registers 176/177).
type JogCog struct {
	Running  bool  `json:"Running"`  // a measurement turns the knob (~80 s, hands off)
	Map      bool  `json:"Map"`      // a map is in use
	Saved    bool  `json:"Saved"`    // the map in use is the saved one
	Failed   bool  `json:"Failed"`   // the last measurement stopped early (knob held, mode changed)
	FlashMap bool  `json:"FlashMap"` // a map is saved in the wheel
	Phase    int32 `json:"Phase"`    // 0 idle, 1 settle, 2/3 sweep forward/back, 4 speeds, 5/6 refine forward/back
	Progress int32 `json:"Progress"` // %, 100 = a finished map
	MapMv    int32 `json:"MapMv"`    // rms of the map in use, mV
}

// Parse decodes a profile as it arrives in CalibrationProfile.Json. An empty string
// yields a nil Profile and no error: a panel with nothing stored reports an empty value,
// which is not a failure.
func Parse(s string) (Profile, error) {
	if s == "" {
		return nil, nil
	}
	var p Profile
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return nil, err
	}
	return p, nil
}

// JSON encodes the profile for CalibrationProfile.Json / SetCalibrationProfile=.
func (p Profile) JSON() (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
