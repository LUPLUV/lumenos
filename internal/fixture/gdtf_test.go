package fixture

import (
	"archive/zip"
	"bytes"
	"testing"
)

const gdtfDescription = `<?xml version="1.0" encoding="UTF-8"?>
<GDTF DataVersion="1.2">
  <FixtureType Name="Beam5R" ShortName="B5R" LongName="Beam 5R Pro" Manufacturer="Acme" FixtureTypeID="00000000-0000-0000-0000-000000000000">
    <DMXModes>
      <DMXMode Name="Standard 8ch" Geometry="Base">
        <DMXChannels>
          <DMXChannel DMXBreak="1" Offset="1,2" Highlight="None" Geometry="Yoke">
            <LogicalChannel Attribute="Pan">
              <ChannelFunction Name="Pan" Attribute="Pan" DMXFrom="0/1" Default="32768/2"/>
            </LogicalChannel>
          </DMXChannel>
          <DMXChannel DMXBreak="1" Offset="3,4" Geometry="Head">
            <LogicalChannel Attribute="Tilt">
              <ChannelFunction Attribute="Tilt" DMXFrom="0/1" Default="0/1"/>
            </LogicalChannel>
          </DMXChannel>
          <DMXChannel DMXBreak="1" Offset="5" Highlight="255/1" Geometry="Head">
            <LogicalChannel Attribute="Dimmer">
              <ChannelFunction Attribute="Dimmer" DMXFrom="0/1" Default="0/1"/>
            </LogicalChannel>
          </DMXChannel>
          <DMXChannel DMXBreak="1" Offset="6" Geometry="Head">
            <LogicalChannel Attribute="Shutter1">
              <ChannelFunction Name="Closed" Attribute="Shutter1" DMXFrom="0/1" Default="255/1"/>
              <ChannelFunction Name="Strobe" Attribute="Shutter1Strobe" DMXFrom="32/1"/>
            </LogicalChannel>
          </DMXChannel>
          <DMXChannel DMXBreak="1" Offset="7" Geometry="Head">
            <LogicalChannel Attribute="Color1"><ChannelFunction Attribute="Color1" DMXFrom="0/1"/></LogicalChannel>
          </DMXChannel>
          <DMXChannel DMXBreak="1" Offset="8" Geometry="Head">
            <LogicalChannel Attribute="Gobo1"><ChannelFunction Attribute="Gobo1" DMXFrom="0/1"/></LogicalChannel>
          </DMXChannel>
          <DMXChannel DMXBreak="1" Offset="None" Geometry="Head">
            <LogicalChannel Attribute="Dimmer"><ChannelFunction Attribute="Dimmer" DMXFrom="0/1"/></LogicalChannel>
          </DMXChannel>
          <DMXChannel DMXBreak="2" Offset="1" Geometry="Head">
            <LogicalChannel Attribute="ColorAdd_R"/>
          </DMXChannel>
        </DMXChannels>
      </DMXMode>
    </DMXModes>
  </FixtureType>
</GDTF>`

func makeGDTF(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseGDTF(t *testing.T) {
	data := makeGDTF(t, map[string]string{
		"description.xml":     gdtfDescription,
		"wheels/gobo1.png":    "not really a png",
		"models/3ds/base.3ds": "",
	})
	def, err := ParseGDTFBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	if def.Manufacturer != "Acme" || def.Name != "Beam 5R Pro" || def.Source != SourceGDTF {
		t.Errorf("identity = %s / %s / %s", def.Manufacturer, def.Name, def.Source)
	}
	if len(def.Modes) != 1 {
		t.Fatalf("modes = %d", len(def.Modes))
	}
	m := def.Modes[0]
	if m.Footprint != 8 {
		t.Errorf("footprint = %d, want 8 (virtual and break-2 channels skipped)", m.Footprint)
	}
	if len(m.Channels) != 6 {
		t.Errorf("channels = %d, want 6", len(m.Channels))
	}
	pan, _ := m.Channel("Pan")
	if !pan.Is16Bit() || pan.Offset != 0 || pan.FineOffset != 1 || pan.Type != TypePan {
		t.Errorf("Pan = %+v", pan)
	}
	if d := pan.Default; d < 0.4999 || d > 0.5001 {
		t.Errorf("Pan default = %v", d)
	}
	dim, _ := m.Channel("Dimmer")
	if dim.Type != TypeDimmer || dim.Offset != 4 || dim.Highlight != 1 {
		t.Errorf("Dimmer = %+v", dim)
	}
	sh, _ := m.Channel("Shutter1")
	if sh.Type != TypeStrobe || sh.Default != 1 || len(sh.Capabilities) != 2 || sh.Capabilities[0].To != 31 {
		t.Errorf("Shutter = %+v", sh)
	}
	if c, _ := m.Channel("Color1"); c.Type != TypeColorWheel {
		t.Errorf("Color1 type = %s", c.Type)
	}
	if g, _ := m.Channel("Gobo1"); g.Type != TypeGobo {
		t.Errorf("Gobo1 type = %s", g.Type)
	}
}

func TestParseGDTFErrors(t *testing.T) {
	if _, err := ParseGDTFBytes([]byte("not a zip")); err == nil {
		t.Error("expected error for non-zip")
	}
	if _, err := ParseGDTFBytes(makeGDTF(t, map[string]string{"other.xml": "<x/>"})); err == nil {
		t.Error("expected error for missing description.xml")
	}
}

func TestGDTFAttributeMapping(t *testing.T) {
	cases := map[string]ChannelType{
		"ColorAdd_R": TypeRed, "ColorAdd_G": TypeGreen, "ColorAdd_B": TypeBlue, "ColorAdd_W": TypeWhite,
		"Gobo2": TypeGobo, "Gobo1PosRotate": TypeGoboRotation, "Prism1": TypePrism,
		"Zoom": TypeZoom, "Focus1": TypeFocus, "Iris": TypeIris, "Frost1": TypeFrost,
		"Control1": TypeControl, "Shutter2Strobe": TypeStrobe, "CTO": TypeCTO,
	}
	for attr, want := range cases {
		if got := gdtfChannelType(attr); got != want {
			t.Errorf("%s → %s, want %s", attr, got, want)
		}
	}
}
