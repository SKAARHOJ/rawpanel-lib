package rawpanellib

import (
	"fmt"
	"sort"

	rwp "github.com/SKAARHOJ/rawpanel-lib/ibeam_rawpanel"
	"github.com/SKAARHOJ/rawpanel-lib/topology"
)

// Topology generation for TouchUI (see the behavioral contract in ibeam-rawpanel.proto):
// after accepting SetTouchUI a panel must advertise a PanelTopology containing one
// TopologyHWcomponent per widget and one Grid per grid-mode page. This file derives that
// topology from a TouchUIConfig so every panel implementation shares the same mapping.

// Type index keys used for TouchUI widget types. Arbitrary but stable values, chosen high
// to stay clear of the low numbers native panel topologies typically use.
const touchUITypeBase uint32 = 100

// touchUICellTenthMM is the nominal size of one grid cell in the abstract topology canvas
// (1/10 mm units, like all topology coordinates). Purely presentational for clients that
// render the topology; panels lay out widgets themselves.
const touchUICellTenthMM = 400
const touchUICellGapTenthMM = 20

// Every grid-mode page fills the whole touch screen: pages overlap rather than stack, and a
// client shows one at a time (which is visible rides HWCavailability bit 31). Each page's
// cells are laid out on this fixed nominal canvas regardless of the page's row/col count, so
// a single canvas→screen scale in placeWidgetsOnTouchScreen fits every page. The absolute
// size is scaled away downstream; only the per-page proportions matter.
const touchUIPageCanvasW = 1000
const touchUIPageCanvasH = 1000

// A derived widget display resolution must stay within the dispatch graphic renderer's
// limits (it rejects displays wider than touchUIMaxDispW or taller than touchUIMaxDispH,
// see reactor dispatch/DFeedback.go) or no graphic is produced at all.
const touchUIMaxDispW = 256
const touchUIMaxDispH = 160

// touchUIMarkerTypeKey is the TypeIndex key for a VIDEO widget's overlay markers. Markers are
// not a WidgetTypeE, so this sits clear of the widget-ordinal range touchUITypeIndexKey spans
// (base+0..12, +50 vertical, +100 editable label).
const touchUIMarkerTypeKey = touchUITypeBase + 200

// touchUIEqBandTypeKey is the TypeIndex key for an EQUALIZER's band parameters, clear of both
// the widget-ordinal range and the marker key above.
const touchUIEqBandTypeKey = touchUITypeBase + 210

// touchUICompressorParamTypeKey is the TypeIndex key for a COMPRESSOR's member parameters,
// clear of the widget-ordinal range, markers, and equalizer band parameters above.
const touchUICompressorParamTypeKey = touchUITypeBase + 220

// touchUIMarkerTypeDef is the type def for one overlay marker HWC. A marker draws nothing on
// the panel itself — it positions a box on its parent VIDEO widget — so it is inert except for
// two capabilities that are NOT decoration, because clients gate feedback on them:
//   - Disp: clients only send text feedback to a component with a display (Reactor:
//     dispatch/DFeedback.go), and a marker's whole purpose is to be driven by a text feedback
//     carrying "x,y[,w,h]". Without it no geometry would ever reach the marker.
//   - Out "rgb": clients only send HWCColor and HWCMode to a component with a colour output
//     (same gate). The marker consumes both — HWCColor overrides its box colour and
//     HWCMode OFF hides it — so without an Out the box could never be coloured, shown or
//     hidden by an ordinary feedback: Reactor initializes every HWC's mode to OFF and only
//     an Intensity setting upgrades it, which is what makes the box show at all.
func touchUIMarkerTypeDef() topology.TopologyHWcTypeDef {
	return topology.TopologyHWcTypeDef{
		W:      touchUICellTenthMM/2 - touchUICellGapTenthMM,
		H:      touchUICellTenthMM/4 - touchUICellGapTenthMM,
		Subidx: -1,
		Desc:   "TouchUI video marker",
		Out:    "rgb",
		Disp:   &topology.TopologyHWcTypeDef_Display{W: 64, H: 16, Subidx: -1, Type: "text"},
		Sub: []topology.TopologyHWcTypeDefSubEl{
			subRect(-70, -20, 140, 40, 4, touchUIStyleFrame),
		},
	}
}

// markerComponents derives one topology component per overlay marker on a VIDEO widget, and
// registers the shared marker type def on first use. Markers MUST be real components: a marker
// exists precisely so a general-purpose client can bind an ordinary feedback to it, and it can
// only do that for an HWC the panel advertises.
//
// They are drawn as a stack inside the parent's rect: a marker has no place of its own on the
// screen (it paints a box on the video), so anchoring it to its parent is what makes it
// recognisable in a client's panel view. Purely presentational — nothing reads these back.
func markerComponents(top *topology.Topology, widget *rwp.TouchUIWidget, parent topology.TopologyHWcomponent, parentW, parentH int) []topology.TopologyHWcomponent {
	markers := widget.GetOptions().GetMarkers()
	if len(markers) == 0 {
		return nil
	}
	if _, known := top.TypeIndex[touchUIMarkerTypeKey]; !known {
		top.TypeIndex[touchUIMarkerTypeKey] = touchUIMarkerTypeDef()
	}

	base := touchUIMarkerTypeDef()
	// Fit the stack to the parent: as wide as it allows, and tall enough that every marker
	// fits however many there are.
	rowH := parentH / (len(markers) + 1)
	override := scaleTypeDef(base, ratio(parentW*3/4, base.W), ratio(rowH, base.H))

	out := make([]topology.TopologyHWcomponent, 0, len(markers))
	for i, m := range markers {
		comp := topology.TopologyHWcomponent{
			Id:           m.GetHWCID(),
			Txt:          fmt.Sprintf("Marker %d", m.GetHWCID()),
			Type:         touchUIMarkerTypeKey,
			X:            parent.X + parentW/8,
			Y:            parent.Y + rowH*(i+1),
			TypeOverride: &override,
		}
		out = append(out, comp)
	}
	return out
}

// touchUIEqBandTypeDef is the type def for one EQUALIZER band parameter HWC. Each is an
// ordinary fader: it emits Absolute and is driven back like a motorized one, so it gets the
// same In/Ext a vertical SLIDER has, and the same text Disp — Reactor gates the whole text
// path on a component having a display (dispatch/DFeedback.go), and a parameter that cannot
// carry "194Hz" is half a control.
func touchUIEqBandTypeDef() topology.TopologyHWcTypeDef {
	return topology.TopologyHWcTypeDef{
		W:      touchUICellTenthMM/2 - touchUICellGapTenthMM,
		H:      touchUICellTenthMM/3 - touchUICellGapTenthMM,
		Subidx: -1,
		Desc:   "TouchUI equalizer band parameter",
		In:     "av",
		Ext:    "pos",
		Out:    "rgb",
		Disp:   &topology.TopologyHWcTypeDef_Display{W: 12, H: 2, Subidx: -1, Type: "text"},
		Sub: []topology.TopologyHWcTypeDefSubEl{
			subRect(-90, -25, 180, 50, 6, touchUIStyleTrack),
			subRect(-70, -8, 60, 16, 4, touchUIStyleHandle),
		},
	}
}

// eqRoleOrder is the order band parameters are stacked in, and the order their rows appear.
// A slice rather than the map below because map iteration is random and the rows must not
// shuffle between two generations of the same layout.
var eqRoleOrder = []rwp.TouchUIEqualizerParam_RoleE{
	rwp.TouchUIEqualizerParam_FREQ,
	rwp.TouchUIEqualizerParam_GAIN,
	rwp.TouchUIEqualizerParam_Q,
	rwp.TouchUIEqualizerParam_SHAPE,
}

// eqRoleAbbrev is what a band parameter is called in the topology when it carries no Label of
// its own. Short because the name shares a cell with the band number.
var eqRoleAbbrev = map[rwp.TouchUIEqualizerParam_RoleE]string{
	rwp.TouchUIEqualizerParam_FREQ:  "Freq",
	rwp.TouchUIEqualizerParam_GAIN:  "Gain",
	rwp.TouchUIEqualizerParam_Q:     "Q",
	rwp.TouchUIEqualizerParam_SHAPE: "Shape",
}

// eqBandComponents derives one topology component per band parameter of an EQUALIZER, and
// registers the shared type def on first use.
//
// Each band parameter MUST be a real component: an EQ is driven from the encoders and faders
// around it far more often than from the glass, and a client can only bind a behavior to an HWC
// the panel advertises — without this, "Band 3 Freq" would not exist as far as a configurator
// is concerned.
//
// They are laid out as a grid inside the parent's rect, one column per band and one row per
// role, which is the arrangement a console puts them in and the only spatial clue available —
// a parameter paints nothing of its own on the screen. Purely presentational; nothing reads
// these positions back.
func eqBandComponents(top *topology.Topology, widget *rwp.TouchUIWidget, parent topology.TopologyHWcomponent, parentW, parentH int) []topology.TopologyHWcomponent {
	params := widget.GetOptions().GetEqBands()
	if len(params) == 0 {
		return nil
	}
	if _, known := top.TypeIndex[touchUIEqBandTypeKey]; !known {
		top.TypeIndex[touchUIEqBandTypeKey] = touchUIEqBandTypeDef()
	}

	// Column per band, ordered by band NUMBER rather than by where the band first appears in
	// the list. The two differ as soon as an editor rewrites a band — a band whose parameters
	// were re-added lands at the end of the list — and the renderer spreads the resting
	// frequencies by band number, so ordering by anything else puts band 1's controls under
	// band 5's handle. Numbers may skip, so it is the rank that places a column.
	bands := make([]uint32, 0, len(params))
	seen := map[uint32]bool{}
	for _, p := range params {
		if !seen[p.GetBand()] {
			seen[p.GetBand()] = true
			bands = append(bands, p.GetBand())
		}
	}
	sort.Slice(bands, func(i, j int) bool { return bands[i] < bands[j] })
	column := make(map[uint32]int, len(bands))
	for i, band := range bands {
		column[band] = i
	}

	// Row per role actually used, in a fixed order. Deriving the rows from what is present
	// rather than from the full role list keeps a frequency-and-gain EQ two rows tall instead
	// of leaving the unused ones as gaps.
	row := map[rwp.TouchUIEqualizerParam_RoleE]int{}
	for _, role := range eqRoleOrder {
		for _, p := range params {
			if p.GetRole() == role {
				row[role] = len(row)
				break
			}
		}
	}
	// Validate rejects unknown roles, but this also runs on configs that never went through
	// it; with no known role there is no row to put a box in, and nothing to divide by.
	if len(row) == 0 {
		return nil
	}

	// The grid is anchored to the BOTTOM half and the boxes are inset within their cells.
	// Filling the widget edge to edge — which a cell-sized box from the top-left corner does —
	// buries the response curve under a wall of components in a client's panel view, and the
	// curve is the thing that identifies the widget.
	gridH := parentH / 2
	cellW := parentW / len(column)
	cellH := gridH / len(row)
	boxW := cellW * 4 / 5
	boxH := cellH * 4 / 5
	base := touchUIEqBandTypeDef()
	override := scaleTypeDef(base, ratio(boxW, base.W), ratio(boxH, base.H))

	out := make([]topology.TopologyHWcomponent, 0, len(params))
	for _, p := range params {
		name := p.GetLabel()
		if name == "" {
			name = fmt.Sprintf("Band %d %s", p.GetBand(), eqRoleAbbrev[p.GetRole()])
		}
		out = append(out, topology.TopologyHWcomponent{
			Id:           p.GetHWCID(),
			Txt:          name,
			Type:         touchUIEqBandTypeKey,
			X:            parent.X + cellW*column[p.GetBand()] + (cellW-boxW)/2,
			Y:            parent.Y + parentH - gridH + cellH*row[p.GetRole()] + (cellH-boxH)/2,
			TypeOverride: &override,
		})
	}
	return out
}

// touchUICompressorParamTypeDef is the type def for one COMPRESSOR member parameter HWC. Each
// is an ordinary fader: it emits Absolute and is driven back like a motorized one, with a text
// Disp so Reactor's text feedback path reaches it (dispatch/DFeedback.go gates on Disp != nil).
func touchUICompressorParamTypeDef() topology.TopologyHWcTypeDef {
	return topology.TopologyHWcTypeDef{
		W:      touchUICellTenthMM/2 - touchUICellGapTenthMM,
		H:      touchUICellTenthMM/3 - touchUICellGapTenthMM,
		Subidx: -1,
		Desc:   "TouchUI compressor parameter",
		In:     "av",
		Ext:    "pos",
		Out:    "rgb",
		Disp:   &topology.TopologyHWcTypeDef_Display{W: 12, H: 2, Subidx: -1, Type: "text"},
		Sub: []topology.TopologyHWcTypeDefSubEl{
			subRect(-90, -25, 180, 50, 6, touchUIStyleTrack),
			subRect(-70, -8, 60, 16, 4, touchUIStyleHandle),
		},
	}
}

// compressorRoleOrder is the left-to-right column order compressor parameters appear in.
var compressorRoleOrder = []rwp.TouchUICompressorParam_RoleE{
	rwp.TouchUICompressorParam_THRESHOLD,
	rwp.TouchUICompressorParam_RATIO,
	rwp.TouchUICompressorParam_KNEE,
	rwp.TouchUICompressorParam_MAKEUP,
	rwp.TouchUICompressorParam_ATTACK,
	rwp.TouchUICompressorParam_RELEASE,
}

// compressorRoleName is what a compressor parameter is called in the topology when it carries
// no Label of its own.
var compressorRoleName = map[rwp.TouchUICompressorParam_RoleE]string{
	rwp.TouchUICompressorParam_THRESHOLD: "Threshold",
	rwp.TouchUICompressorParam_RATIO:     "Ratio",
	rwp.TouchUICompressorParam_KNEE:      "Knee",
	rwp.TouchUICompressorParam_MAKEUP:    "Makeup",
	rwp.TouchUICompressorParam_ATTACK:    "Attack",
	rwp.TouchUICompressorParam_RELEASE:   "Release",
}

// compressorParamComponents derives one topology component per member parameter of a
// COMPRESSOR, and registers the shared type def on first use. Each parameter is laid out as a
// column anchored to the bottom half of the parent's rect so the transfer curve above remains
// visible — the same convention eqBandComponents uses.
func compressorParamComponents(top *topology.Topology, widget *rwp.TouchUIWidget, parent topology.TopologyHWcomponent, parentW, parentH int) []topology.TopologyHWcomponent {
	params := widget.GetOptions().GetParams()
	if len(params) == 0 {
		return nil
	}

	column := map[rwp.TouchUICompressorParam_RoleE]int{}
	for _, role := range compressorRoleOrder {
		for _, p := range params {
			if p.GetRole() == role {
				column[role] = len(column)
				break
			}
		}
	}
	if len(column) == 0 {
		return nil
	}
	if _, known := top.TypeIndex[touchUICompressorParamTypeKey]; !known {
		top.TypeIndex[touchUICompressorParamTypeKey] = touchUICompressorParamTypeDef()
	}

	gridH := parentH / 2
	cellW := parentW / len(column)
	boxW := cellW * 4 / 5
	boxH := gridH * 4 / 5
	base := touchUICompressorParamTypeDef()
	override := scaleTypeDef(base, ratio(boxW, base.W), ratio(boxH, base.H))

	out := make([]topology.TopologyHWcomponent, 0, len(params))
	for _, p := range params {
		col, ok := column[p.GetRole()]
		if !ok {
			continue
		}
		name := p.GetLabel()
		if name == "" {
			name = compressorRoleName[p.GetRole()]
		}
		out = append(out, topology.TopologyHWcomponent{
			Id:           p.GetHWCID(),
			Txt:          name,
			Type:         touchUICompressorParamTypeKey,
			X:            parent.X + cellW*col + (cellW-boxW)/2,
			Y:            parent.Y + parentH - gridH + (gridH-boxH)/2,
			TypeOverride: &override,
		})
	}
	return out
}

// touchUITypeIndexKey derives the TypeIndex key for a widget. It MUST discriminate on every
// option that changes the type def below, or two widgets of the same type with different
// options collide in TypeIndex and the second silently inherits the first's drawing.
func touchUITypeIndexKey(t rwp.TouchUIWidget_WidgetTypeE, opts *rwp.TouchUIWidgetOptions) uint32 {
	key := touchUITypeBase + uint32(t)
	if opts.GetVertical() {
		key += 50 // orientation variants get their own type defs (e.g. vertical sliders)
	}
	if t == rwp.TouchUIWidget_LABEL && opts.GetEditKind() != rwp.TouchUIWidgetOptions_NONE {
		key += 100 // an editable label draws as a field with a caret and takes input
	}
	return key
}

// Styles for the widget sub-elements below. Clients render sub elements straight into their
// SVG, so these follow the same inline-style convention native panel topologies use.
const (
	touchUIStyleTrack  = "fill:#2b2b2b;stroke-width:1px;stroke:#141414;"
	touchUIStyleFrame  = "fill:#1e1e1e;stroke-width:1px;stroke:#141414;"
	touchUIStyleHandle = "fill:#4a9eff;"
	touchUIStyleBar    = "fill:#4caf50;"
	touchUIStyleAccent = "fill:#9e9e9e;"
)

// subRect is a rounded rectangle sub-element. X/Y are offsets from the component centre to
// the rectangle's top-left corner (the convention clients apply when rendering).
func subRect(x, y, w, h, radius int, style string) topology.TopologyHWcTypeDefSubEl {
	return topology.TopologyHWcTypeDefSubEl{ObjType: "r", X: x, Y: y, W: w, H: h, Rx: radius, Ry: radius, Style: style}
}

// subCircle is a circular sub-element; X/Y offset its centre from the component centre.
func subCircle(x, y, r int, style string) topology.TopologyHWcTypeDefSubEl {
	return topology.TopologyHWcTypeDefSubEl{ObjType: "c", X: x, Y: y, R: r, Style: style}
}

// ratio is the scale factor taking from to to, guarding the degenerate from==0 case.
func ratio(to, from int) float64 {
	if from == 0 {
		return 1
	}
	return float64(to) / float64(from)
}

// scaleTypeDef returns def resized by the given factors, scaling the sub-element geometry
// along with W/H so a widget's drawing survives both row/col spans and being fitted onto a
// panel's touch screen. Circles scale uniformly to stay circular.
func scaleTypeDef(def topology.TopologyHWcTypeDef, scaleX, scaleY float64) topology.TopologyHWcTypeDef {
	out := def
	out.W = int(float64(def.W) * scaleX)
	out.H = int(float64(def.H) * scaleY)

	uniform := scaleX
	if scaleY < uniform {
		uniform = scaleY
	}
	if len(def.Sub) > 0 {
		subs := make([]topology.TopologyHWcTypeDefSubEl, len(def.Sub))
		for i, s := range def.Sub {
			s.X = int(float64(s.X) * scaleX)
			s.Y = int(float64(s.Y) * scaleY)
			s.W = int(float64(s.W) * scaleX)
			s.H = int(float64(s.H) * scaleY)
			s.R = int(float64(s.R) * uniform)
			s.Rx = int(float64(s.Rx) * scaleX)
			s.Ry = int(float64(s.Ry) * scaleY)
			subs[i] = s
		}
		out.Sub = subs
	}
	return out
}

func touchUITypeDef(t rwp.TouchUIWidget_WidgetTypeE, opts *rwp.TouchUIWidgetOptions) topology.TopologyHWcTypeDef {
	vertical := opts.GetVertical()
	def := topology.TopologyHWcTypeDef{
		W:      touchUICellTenthMM - touchUICellGapTenthMM,
		H:      touchUICellTenthMM - touchUICellGapTenthMM,
		Subidx: -1,
	}
	switch t {
	case rwp.TouchUIWidget_BUTTON:
		def.In = "b"
		def.Out = "rgb"
		def.Desc = "TouchUI button"
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 64, H: 32, Subidx: -1, Type: "touch"}
	case rwp.TouchUIWidget_TOGGLE:
		def.In = "b"
		def.Out = "rgb"
		def.Desc = "TouchUI toggle"
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 64, H: 32, Subidx: -1, Type: "touch"}
		def.Sub = []topology.TopologyHWcTypeDefSubEl{
			subRect(-90, -40, 180, 80, 40, touchUIStyleTrack),
			subCircle(-45, 0, 32, touchUIStyleAccent),
		}
	case rwp.TouchUIWidget_SLIDER:
		def.Desc = "TouchUI slider"
		def.Ext = "pos" // position feedback: driven like a motorized fader when the value changes externally
		// Prints a caption - on the bar for BAR, under the track for LINE - so it is a text
		// component to a client, which Capabilities() has always advertised. See the KNOB case
		// below for why the Disp is what actually lets a behavior's text reach the panel.
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 12, H: 3, Subidx: -1, Type: "text"}
		if vertical {
			def.In = "av"
			def.H = 2*touchUICellTenthMM - touchUICellGapTenthMM
			def.Sub = []topology.TopologyHWcTypeDefSubEl{
				subRect(-20, -350, 40, 700, 20, touchUIStyleTrack),
				subRect(-75, -28, 150, 56, 12, touchUIStyleHandle),
			}
		} else {
			def.In = "ah"
			def.W = 2*touchUICellTenthMM - touchUICellGapTenthMM
			def.Sub = []topology.TopologyHWcTypeDefSubEl{
				subRect(-350, -20, 700, 40, 20, touchUIStyleTrack),
				subRect(-28, -75, 56, 150, 12, touchUIStyleHandle),
			}
		}
		def.Subidx = 1 // the handle: clients move this element with the absolute value
	case rwp.TouchUIWidget_KNOB:
		def.In = "ar"   // analog rotary (absolute 0..1000 dial)
		def.Ext = "pos" // position feedback: driven like a motorized fader when the value changes externally
		def.Desc = "TouchUI knob (rotary fader)"
		// The dial prints a caption in the middle of the ring, so it is a text component as
		// far as a client is concerned - Capabilities() has always advertised KNOB with
		// TouchUIStateText. Without a Disp here Reactor gates the whole text path off
		// (dispatch/DFeedback.go: "if typeDef.Disp != nil") and a behavior's Title/Textline1/
		// Textline2 never leave the host. Sized in characters, like the LABEL display.
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 12, H: 3, Subidx: -1, Type: "text"}
		def.Sub = []topology.TopologyHWcTypeDefSubEl{
			subCircle(0, 0, 150, touchUIStyleTrack),
			subRect(-8, -140, 16, 70, 4, touchUIStyleHandle),
		}
	case rwp.TouchUIWidget_ENCODER:
		def.In = "pb" // pulsed + push (the -/+ taps pulse, the center is the push)
		def.Desc = "TouchUI encoder"
		// The center key prints a caption, so it is a text component like the KNOB above,
		// and Capabilities() advertises ENCODER with TouchUIStateText. The Disp is what
		// actually opens that path: Reactor gates text on it (dispatch/DFeedback.go), and a
		// component without one is also drawn with a label of its own by the simulator -
		// which lands on top of the caption the renderer already draws on the live screen.
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 12, H: 3, Subidx: -1, Type: "text"}
		def.Sub = []topology.TopologyHWcTypeDefSubEl{
			subCircle(0, 0, 150, touchUIStyleTrack),
			subRect(-130, -8, 60, 16, 4, touchUIStyleAccent),
			subRect(70, -8, 60, 16, 4, touchUIStyleAccent),
		}
	case rwp.TouchUIWidget_METER:
		def.Desc = "TouchUI meter"
		def.Ext = "steps"
		def.Sub = []topology.TopologyHWcTypeDefSubEl{subRect(-150, -70, 300, 140, 8, touchUIStyleFrame)}
		for i := 0; i < 8; i++ {
			def.Sub = append(def.Sub, subRect(-132+i*34, -50, 26, 100, 3, touchUIStyleBar))
		}
	case rwp.TouchUIWidget_LABEL:
		def.Desc = "TouchUI label"
		def.Out = "rgb"
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 20, H: 3, Subidx: -1, Type: "text"}
		if opts.GetEditKind() != rwp.TouchUIWidgetOptions_NONE {
			// A tap opens the keyboard and the commit rides a Text event, for which the
			// topology "in" vocabulary has no letter. "b" is the honest minimum — it says
			// the component takes a touch, which every client already understands.
			def.In = "b"
			def.Desc = "TouchUI editable label"
			def.Sub = []topology.TopologyHWcTypeDefSubEl{
				subRect(-170, -40, 340, 80, 6, touchUIStyleFrame), // the field
				subRect(150, -26, 4, 52, 0, touchUIStyleHandle),   // the caret
			}
		} else if !opts.GetNoTapEvents() {
			def.In = "b" // labels have always emitted taps; the topology just never said so
		}
	case rwp.TouchUIWidget_IMAGE:
		def.In = "b" // tap events (unless NoTapEvents)
		def.Desc = "TouchUI image"
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 128, H: 96, Subidx: -1, Type: "touch"}
	case rwp.TouchUIWidget_VIDEO:
		// Two input types: the tap pair (unless NoTapEvents) and the 2D position of the touch.
		// Clients read only the first token (topology.getInputType cuts at the comma), so a
		// video region still presents as a button to anything that has not been taught "xy".
		def.In = "b,xy"
		def.Desc = "TouchUI video region"
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 320, H: 180, Subidx: -1, Type: "touch"}
	case rwp.TouchUIWidget_DROPDOWN:
		def.In = "av" // absolute: selected index (0..N-1)
		def.Ext = "steps"
		// Without "rgb" a client's HWCColor never reaches this component at all — Reactor
		// gates the whole colour path on it — which is why colour was dead here even
		// though the capability has always been advertised.
		def.Out = "rgb"
		def.Desc = "TouchUI dropdown"
		// One cell: only the closed field is on the grid. The option list is drawn over the
		// neighbouring widgets while open, so it costs no layout height of its own.
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 64, H: 32, Subidx: -1, Type: "text"}
		def.Sub = []topology.TopologyHWcTypeDefSubEl{
			subRect(-150, -50, 300, 100, 6, touchUIStyleTrack), // the closed field
			subRect(105, -15, 30, 30, 3, touchUIStyleHandle),   // the chevron
		}
	case rwp.TouchUIWidget_XYPAD:
		def.In = "xy" // 2D absolute (or relative) vector input
		def.Desc = "TouchUI XY pad"
		def.W = 2*touchUICellTenthMM - touchUICellGapTenthMM
		def.H = 2*touchUICellTenthMM - touchUICellGapTenthMM
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 128, H: 128, Subidx: -1, Type: "touch"}
		def.Sub = []topology.TopologyHWcTypeDefSubEl{
			subRect(-350, -350, 700, 700, 12, touchUIStyleFrame),
			subRect(-4, -350, 8, 700, 0, touchUIStyleTrack),
			subRect(-350, -4, 700, 8, 0, touchUIStyleTrack),
			subCircle(0, 0, 40, touchUIStyleHandle),
		}
	case rwp.TouchUIWidget_COMPRESSOR:
		def.Desc = "TouchUI compressor curve" // container emits nothing; member params are separate fader HWCs (see compressorParamComponents)
		def.W = 2*touchUICellTenthMM - touchUICellGapTenthMM
		def.H = 2*touchUICellTenthMM - touchUICellGapTenthMM
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 160, H: 128, Subidx: -1, Type: "touch"}
	case rwp.TouchUIWidget_EQUALIZER:
		// Container emits nothing; the band params are separate fader HWCs (see eqBandComponents).
		// Wider than tall: a frequency response is read across the spectrum, so an EQ that is not at
		// least twice as wide as it is high shows nothing useful.
		def.Desc = "TouchUI equalizer curve"
		def.Out = "rgb" // HWCColor recolours the curve; without an Out, Reactor never sends it
		def.W = 4*touchUICellTenthMM - touchUICellGapTenthMM
		def.H = 2*touchUICellTenthMM - touchUICellGapTenthMM
		def.Disp = &topology.TopologyHWcTypeDef_Display{W: 256, H: 128, Subidx: -1, Type: "touch"}
	}
	return def
}

// TouchUIConfigToTopology derives the PanelTopology a panel advertises while the given
// TouchUI config is active. Grid-mode pages become topology Grids, each laid out to fill the
// whole screen (pages overlap; a client shows one at a time and reads which via
// HWCavailability bit 31); widgets with row/col spans are referenced from their top-left cell
// only (topology rules forbid multiple references to the same HWC id). The caller merges the
// result with any native topology before sending PanelTopology.
func TouchUIConfigToTopology(cfg *rwp.TouchUIConfig) *topology.Topology {
	top := &topology.Topology{
		Title:     cfg.GetTitle(),
		TypeIndex: map[uint32]topology.TopologyHWcTypeDef{},
	}

	for _, page := range cfg.GetPages() {
		gridMode := page.GetGridRows() > 0 && page.GetGridCols() > 0

		var grid *topology.Grid
		var cellW, cellH, gapW, gapH float64
		if gridMode {
			grid = &topology.Grid{
				Title: page.GetTitle(),
				Rows:  page.GetGridRows(),
				Cols:  page.GetGridCols(),
			}
			grid.HWcMap = make([][]topology.GridElement, page.GetGridRows())
			for r := range grid.HWcMap {
				grid.HWcMap[r] = make([]topology.GridElement, page.GetGridCols())
				for c := range grid.HWcMap[r] {
					grid.HWcMap[r][c] = topology.GridElement{Ids: []uint32{}}
				}
			}
			// Fit this page's cells to the fixed nominal canvas so it fills the whole
			// screen. A gap proportional to the cell keeps the visual spacing constant
			// across pages of different densities.
			cellW = float64(touchUIPageCanvasW) / float64(page.GetGridCols())
			cellH = float64(touchUIPageCanvasH) / float64(page.GetGridRows())
			gapFrac := float64(touchUICellGapTenthMM) / float64(touchUICellTenthMM)
			gapW = cellW * gapFrac
			gapH = cellH * gapFrac
		}

		for _, widget := range page.GetWidgets() {
			wOpts := widget.GetOptions()
			typeKey := touchUITypeIndexKey(widget.GetType(), wOpts)
			if _, known := top.TypeIndex[typeKey]; !known {
				top.TypeIndex[typeKey] = touchUITypeDef(widget.GetType(), wOpts)
			}

			comp := topology.TopologyHWcomponent{
				Id:   widget.GetHWCID(),
				Txt:  widget.GetLabel(),
				Type: typeKey,
			}
			if comp.Txt == "" {
				comp.Txt = fmt.Sprintf("Widget %d", widget.GetHWCID())
			}

			// The parent's extent on the abstract canvas, so markers can be laid out inside it.
			var parentW, parentH int

			if gridMode {
				row, col := widget.GetRow(), widget.GetCol() // 1-based
				if row < 1 || col < 1 || row > page.GetGridRows() || col > page.GetGridCols() {
					continue // out-of-grid widgets are dropped from the topology; validation rejects them earlier
				}
				comp.X = int(float64(col-1)*cellW + gapW/2)
				comp.Y = int(float64(row-1)*cellH + gapH/2)
				rowSpan, colSpan := widget.GetRowSpan(), widget.GetColSpan()
				if rowSpan == 0 {
					rowSpan = 1
				}
				if colSpan == 0 {
					colSpan = 1
				}
				// Fit the widget to its grid cell(s). A type's intrinsic size can exceed a
				// single cell (a horizontal slider defaults to two cells wide, an XY pad two
				// tall), so scale to the span always — not only when it is >1 — otherwise a
				// single-cell widget keeps its oversized default and spills past the screen.
				base := touchUITypeDef(widget.GetType(), wOpts)
				spanW := int(float64(colSpan)*cellW - gapW)
				spanH := int(float64(rowSpan)*cellH - gapH)
				override := scaleTypeDef(base, ratio(spanW, base.W), ratio(spanH, base.H))
				comp.TypeOverride = &override
				grid.HWcMap[row-1][col-1].Ids = append(grid.HWcMap[row-1][col-1].Ids, widget.GetHWCID())
				parentW, parentH = spanW, spanH
			} else {
				// Free layout: pixel coordinates on the capability-reported screen, mapped 1:1
				// onto the abstract 1/10mm topology canvas.
				comp.X = int(widget.GetX())
				comp.Y = int(widget.GetY())
				base := touchUITypeDef(widget.GetType(), wOpts)
				parentW, parentH = base.W, base.H
				if widget.GetW() > 0 || widget.GetH() > 0 {
					override := base
					override.W = int(widget.GetW())
					override.H = int(widget.GetH())
					comp.TypeOverride = &override
					parentW, parentH = override.W, override.H
				}
			}

			top.HWc = append(top.HWc, comp)
			top.HWc = append(top.HWc, markerComponents(top, widget, comp, parentW, parentH)...)
			top.HWc = append(top.HWc, compressorParamComponents(top, widget, comp, parentW, parentH)...)
			top.HWc = append(top.HWc, eqBandComponents(top, widget, comp, parentW, parentH)...)
		}

		if gridMode {
			top.Grids = append(top.Grids, *grid)
		}
	}

	return top
}

// mergeTypeKeyOffset shifts TouchUI widget type-index keys into a high range when merging
// with a native topology. Widget type keys are touchUITypeBase (100) + widget-type ordinal
// (+50 vertical, +100 editable label), i.e. ~100..205 — squarely inside the range panels use for native type
// keys (the AirFlyTouch uses 130/132/135/136/140/324). Offsetting by a large constant keeps
// the two sets disjoint in the merged TypeIndex.
const mergeTypeKeyOffset uint32 = 100000

// MergeTopology combines a panel's native topology (base) with the TouchUI widget topology
// (widget, from TouchUIConfigToTopology) into the single PanelTopology a hybrid panel (e.g.
// AirFlyTouch: physical buttons + a touchscreen) advertises while a config is active. The
// HWc arrays and Grids are concatenated so native components and widgets coexist; the widget
// TypeIndex keys are offset by mergeTypeKeyOffset (rewriting each widget component's Type and
// any grid MasterTypeIndex) so they never collide with native type keys. Widget grids are
// stacked below the native grids in the abstract cell space. Either argument may be nil.
func MergeTopology(base, widget *topology.Topology) *topology.Topology {
	if base == nil {
		base = &topology.Topology{}
	}
	if widget == nil {
		widget = &topology.Topology{}
	}

	out := &topology.Topology{TypeIndex: map[uint32]topology.TopologyHWcTypeDef{}}
	out.Title = base.Title
	if out.Title == "" {
		out.Title = widget.Title
	}
	// Whether the panel can be worn turned is the chassis's property, so it comes from the
	// native half; a widget topology is laid out on a screen and has no opinion about it.
	out.Rotatable = base.Rotatable

	// Native components + type index, verbatim.
	out.HWc = append(out.HWc, base.HWc...)
	for k, v := range base.TypeIndex {
		out.TypeIndex[k] = v
	}
	out.Grids = append(out.Grids, base.Grids...)

	// Widget type index, offset into a clear range.
	for k, v := range widget.TypeIndex {
		out.TypeIndex[k+mergeTypeKeyOffset] = v
	}
	// Widget components, placed on the panel's touch screen and with Type rewritten to
	// the offset key.
	placed := placeWidgetsOnTouchScreen(base, widget)
	for _, comp := range placed {
		if comp.Type != 0 {
			comp.Type += mergeTypeKeyOffset
		}
		out.HWc = append(out.HWc, comp)
	}
	// Widget grids, stacked below the native grids so the two never overlap.
	yOffset := gridExtentY(base.Grids)
	for _, g := range widget.Grids {
		g.TopLeftCellIndexY += yOffset
		if g.MasterTypeIndex != 0 {
			g.MasterTypeIndex += mergeTypeKeyOffset
		}
		out.Grids = append(out.Grids, g)
	}

	return out
}

// StripMergedTouchUI returns a copy of t with the folded TouchUI widget layer removed, leaving
// only the panel's native (physical) topology — the inverse of the widget half of
// MergeTopology. Widget components carry a Type at or above mergeTypeKeyOffset, widget
// type-index keys sit in the same high range, and widget grids reference those components; all
// three are dropped. Persisting a panel's advertised topology as its physical profile must go
// through this: a hybrid touch panel (e.g. AirFlyTouch) advertises native HWCs plus the
// current config's widgets, and saving that verbatim bakes the widgets into the base, which is
// then re-folded on every later load. Returns nil when t is nil.
func StripMergedTouchUI(t *topology.Topology) *topology.Topology {
	if t == nil {
		return nil
	}

	out := &topology.Topology{
		Title:     t.Title,
		TypeIndex: map[uint32]topology.TopologyHWcTypeDef{},
		// Dropping the widgets leaves the chassis, which is what can be worn turned; this is
		// persisted as the physical profile, so losing it here would make the panel look
		// fixed-mount for good.
		Rotatable: t.Rotatable,
	}

	widgetIDs := map[uint32]bool{}
	for _, comp := range t.HWc {
		if comp.Type >= mergeTypeKeyOffset {
			widgetIDs[comp.Id] = true
			continue
		}
		out.HWc = append(out.HWc, comp)
	}
	for k, v := range t.TypeIndex {
		if k >= mergeTypeKeyOffset {
			continue
		}
		out.TypeIndex[k] = v
	}
	for _, g := range t.Grids {
		if gridReferencesWidgets(g, widgetIDs) {
			continue
		}
		out.Grids = append(out.Grids, g)
	}
	return out
}

// gridReferencesWidgets reports whether a grid belongs to the TouchUI widget layer: its master
// type is in the offset range, or any cell references a widget component. Native and widget
// HWCs are disjoint (MergeTopology keeps them so), so a single widget reference is decisive.
func gridReferencesWidgets(g topology.Grid, widgetIDs map[uint32]bool) bool {
	if g.MasterTypeIndex >= mergeTypeKeyOffset {
		return true
	}
	for _, row := range g.HWcMap {
		for _, cell := range row {
			for _, id := range cell.Ids {
				if widgetIDs[id] {
					return true
				}
			}
		}
	}
	return false
}

// touchScreenArea returns the rectangle a panel's touch display occupies in its native
// topology, in the same 1/10 mm units as every other component: the HWc whose type
// declares a "touch" display (e.g. the AirFlyTouch's "Screen" component). Coordinates are
// the rectangle's top-left corner, since component X/Y are centers. ok is false when the
// topology has no touch display.
func touchScreenArea(base *topology.Topology) (left, top, width, height int, ok bool) {
	for _, comp := range base.HWc {
		def, found := base.TypeIndex[comp.Type]
		if !found {
			continue
		}
		if comp.TypeOverride != nil {
			def = *comp.TypeOverride
		}
		if def.Disp == nil || def.Disp.Type != "touch" || def.W <= 0 || def.H <= 0 {
			continue
		}
		return comp.X - def.W/2, comp.Y - def.H/2, def.W, def.H, true
	}
	return 0, 0, 0, 0, false
}

// widgetCanvasSize returns the extent of the coordinate space TouchUIConfigToTopology laid
// the widgets out in: the fixed nominal canvas for grid-mode configs (every page is fitted
// to it, so the pages overlap and each fills the screen), or the screen's pixel dimensions
// for free-layout ones (where widget X/Y/W/H are screen pixels).
func widgetCanvasSize(widget *topology.Topology, screenPixelW, screenPixelH int) (w, h int) {
	if len(widget.Grids) > 0 {
		return touchUIPageCanvasW, touchUIPageCanvasH
	}
	return screenPixelW, screenPixelH
}

// placeWidgetsOnTouchScreen maps the widget topology's own coordinate space onto the area
// the panel's touch screen physically occupies, so a client rendering the merged topology
// draws widgets on the screen instead of over the panel's top-left corner. It also converts
// the widget layout's top-left cell coordinates to the center coordinates topology
// components use. Widgets are returned unchanged when the base topology declares no touch
// display, or when either coordinate space is degenerate.
//
// All grid pages share the one physical screen, so each page is fitted to the whole screen
// area and the pages overlap rather than stack; which page is currently visible is reported
// separately via HWCavailability (bit 31 = offscreen).
func placeWidgetsOnTouchScreen(base, widget *topology.Topology) []topology.TopologyHWcomponent {
	left, top, screenW, screenH, ok := touchScreenArea(base)
	if !ok {
		return widget.HWc
	}

	var pixelW, pixelH int
	for _, comp := range base.HWc {
		if def, found := base.TypeIndex[comp.Type]; found && def.Disp != nil && def.Disp.Type == "touch" {
			pixelW, pixelH = def.Disp.W, def.Disp.H
			break
		}
	}
	canvasW, canvasH := widgetCanvasSize(widget, pixelW, pixelH)
	if canvasW <= 0 || canvasH <= 0 {
		return widget.HWc
	}

	scaleX := float64(screenW) / float64(canvasW)
	scaleY := float64(screenH) / float64(canvasH)

	placed := make([]topology.TopologyHWcomponent, 0, len(widget.HWc))
	for _, comp := range widget.HWc {
		def, found := widget.TypeIndex[comp.Type]
		if comp.TypeOverride != nil {
			def = *comp.TypeOverride
			found = true
		}
		if !found {
			placed = append(placed, comp)
			continue
		}

		// A type def with no height is a circle of diameter W; keep it circular by
		// scaling it uniformly rather than letting it become an ellipse.
		w, h := def.W, def.H
		circle := h <= 0
		if circle {
			h = w
		}

		override := scaleTypeDef(def, scaleX, scaleY)
		if circle {
			uniform := scaleX
			if scaleY < uniform {
				uniform = scaleY
			}
			override.W = int(float64(w) * uniform)
			override.H = 0
		}

		if def.Disp != nil && def.Disp.Type == "touch" {
			// A widget draws onto the panel's touch screen, which is a full colour display.
			// "touch" says how the screen takes input, not what it can show, and renderers pick
			// a colour depth from this type — left as "touch" it matches neither "color" nor
			// "gray" and the widget is rendered monochrome, dropping every colour in it.
			// Always a fresh Disp: scaleTypeDef copies the def by value, so the pointer is
			// still the screen's own and must not be written through.
			disp := &topology.TopologyHWcTypeDef_Display{Type: "color", Subidx: def.Disp.Subidx, W: def.Disp.W, H: def.Disp.H}

			if pixelW > 0 && pixelH > 0 {
				dispW := override.W * pixelW / screenW
				dispH := override.H * pixelH / screenH
				// Scale down to fit the dispatch renderer's limits, preserving the cell aspect.
				if dispW > touchUIMaxDispW {
					dispH = dispH * touchUIMaxDispW / dispW
					dispW = touchUIMaxDispW
				}
				if dispH > touchUIMaxDispH {
					dispW = dispW * touchUIMaxDispH / dispH
					dispH = touchUIMaxDispH
				}
				if dispW > 0 && dispH > 0 {
					disp.W = dispW
					disp.H = dispH
				}
			}
			override.Disp = disp
		}
		comp.TypeOverride = &override

		comp.X = left + int((float64(comp.X)+float64(w)/2)*scaleX)
		comp.Y = top + int((float64(comp.Y)+float64(h)/2)*scaleY)

		placed = append(placed, comp)
	}
	return placed
}

// gridExtentY returns the largest TopLeftCellIndexY+Rows across the grids (0 for none),
// i.e. the first free row index below them in the abstract cell space.
func gridExtentY(grids []topology.Grid) uint32 {
	var maxY uint32
	for _, g := range grids {
		if end := g.TopLeftCellIndexY + g.Rows; end > maxY {
			maxY = end
		}
	}
	return maxY
}
