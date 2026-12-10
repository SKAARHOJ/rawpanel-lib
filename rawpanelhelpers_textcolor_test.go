package rawpanellib

import (
	"testing"

	monogfx "github.com/SKAARHOJ/rawpanel-lib/ibeam_lib_monogfx"
	rwp "github.com/SKAARHOJ/rawpanel-lib/ibeam_rawpanel"
)

func rgbColor(r, g, b uint32) *rwp.Color {
	return &rwp.Color{ColorRGB: &rwp.ColorRGB{Red: r, Green: g, Blue: b}}
}

// Dim RGB colours used to collapse to black, because the tile went through the 6-bit
// UniSketch colour (2 bits per channel) on the way. They must keep their 16-bit value.
func TestWriteDisplayTileRGBColorsKeepPrecision(t *testing.T) {
	cases := []struct{ r, g, b uint32 }{
		{0x20, 0x30, 0x40}, {0x40, 0x00, 0x00}, {0x18, 0x30, 0x48}, {0xFF, 0x80, 0x00}, {0xFF, 0xFF, 0xFF}, {0, 0, 0},
	}
	for _, c := range cases {
		txt := &rwp.HWCText{Title: "T", BackgroundColor: rgbColor(c.r, c.g, c.b), PixelColor: rgbColor(c.b, c.g, c.r)}
		disp := WriteDisplayTileNew(txt, 64, 32, 0, 0)
		wantBckg := monogfx.RGBToRGB16Bit(uint8(c.r), uint8(c.g), uint8(c.b))
		wantPix := monogfx.RGBToRGB16Bit(uint8(c.b), uint8(c.g), uint8(c.r))
		if disp.OLEDBckgColor != wantBckg || disp.OLEDPixelColor != wantPix {
			t.Errorf("rgb %02x%02x%02x: bckg %016b pix %016b, want %016b %016b", c.r, c.g, c.b, disp.OLEDBckgColor, disp.OLEDPixelColor, wantBckg, wantPix)
		}
		if (c.r|c.g|c.b) != 0 && disp.OLEDBckgColor == 0 {
			t.Errorf("rgb %02x%02x%02x rendered black", c.r, c.g, c.b)
		}
	}
}

// Colour indexes keep going through the UniSketch palette, unchanged.
func TestWriteDisplayTileIndexColorsUnchanged(t *testing.T) {
	for idx := uint32(0); idx < 19; idx++ {
		col := &rwp.Color{ColorIndex: &rwp.ColorIndex{Index: rwp.ColorIndex_Colors(idx)}}
		txt := &rwp.HWCText{Title: "T", BackgroundColor: col, PixelColor: col}
		disp := WriteDisplayTileNew(txt, 64, 32, 0, 0)
		ref := monogfx.MonoImg{}
		ref.NewImage(64, 32)
		ref.SetOLEDBckgColor(convertToColorRGB16bit(*col))
		ref.SetOLEDPixelColor(convertToColorRGB16bit(*col))
		if disp.OLEDBckgColor != ref.OLEDBckgColor || disp.OLEDPixelColor != ref.OLEDPixelColor {
			t.Errorf("index %d changed: %016b/%016b want %016b/%016b", idx, disp.OLEDBckgColor, disp.OLEDPixelColor, ref.OLEDBckgColor, ref.OLEDPixelColor)
		}
	}
}

// The rendered tile image carries the colour: a #203040 background reads back close to #203040.
func TestRenderHWCTextToTileRGBBackground(t *testing.T) {
	txt := &rwp.HWCText{Title: "T", BackgroundColor: rgbColor(0x20, 0x30, 0x40)}
	img := asRGBA(t, RenderHWCTextToTile(txt, 64, 32, TileTextSettings{}))
	c := img.RGBAAt(63, 31)
	near := func(got uint8, want int) bool { d := int(got) - want; return d > -9 && d < 9 }
	if !near(c.R, 0x20) || !near(c.G, 0x30) || !near(c.B, 0x40) {
		t.Errorf("corner pixel %v, want about #203040", c)
	}
}
