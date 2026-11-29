package testutil

import "bytes"

// TerrainGlobalsFixture adds the version's shared terrain tables to a minimal
// fixture: recovery, status recovery and the window info display, plus the
// FE7/FE8 ballista table. Class 1's normal movement pointer aliases the info
// payload, mirroring the native shared consumer.
func NewTerrainGlobalsFixture(version string) *FixtureBuilder {
	type sites struct {
		rec      int
		status   int
		info     int
		ballista int
	}
	var f *FixtureBuilder
	count, normal := 65, 56
	var v sites
	switch version {
	case "FE6":
		f = NewMinimalFE6()
		count, normal = 51, 52
		v = sites{0x192D0, 0x192E0, 0x72DC4, 0}
	case "FE7U":
		f = NewMinimalFE7U()
		v = sites{0x19B2C, 0x19B3C, 0x85578, 0x187E8}
	case "FE7J":
		f = NewMinimalFE7J()
		v = sites{0x19F0C, 0x19F1C, 0x85F78, 0x18BD8}
	case "FE8U":
		f = NewMinimalFE8U()
		v = sites{0x1A264, 0x1A274, 0x8CA5C, 0x18D60}
	case "FE8J":
		f = NewMinimalFE8J()
		v = sites{0x19F34, 0x19F44, 0x8ED58, 0x18A74}
	default:
		panic("unsupported fixture version")
	}
	const recoveryAt, statusAt, infoAt, ballistaAt = 0x340000, 0x340100, 0x340200, 0x340300
	f.MarkPosition("terrain_recovery", recoveryAt)
	f.MarkPosition("terrain_status", statusAt)
	f.MarkPosition("terrain_info", infoAt)
	f.MarkPosition("terrain_ballista", ballistaAt)
	f.MarkPosition("terrain_recovery_site", v.rec)
	f.MarkPosition("terrain_status_site", v.status)
	f.MarkPosition("terrain_info_site", v.info)
	f.MarkPosition("terrain_ballista_site", v.ballista)
	write := func(site, at int, fill byte) {
		raw := bytes.Repeat([]byte{
			fill,
		}, count+4)
		raw[0], raw[2], raw[count-1] = 0xFF, 0xFE, 0x80
		copy(raw[count:], []byte{
			0xA1,
			0xB2,
			0xC3,
			0xD4,
		})
		f.WriteAt(at, raw)
		if site != 0 {
			f.WritePointer(site, at)
		}
	}
	write(v.rec, recoveryAt, 0)
	write(v.status, statusAt, 1)
	write(v.info, infoAt, 2)
	if v.ballista != 0 {
		write(v.ballista, ballistaAt, 3)
	}
	// The window info payload shares the class's normal movement load.
	stride := 84
	if version == "FE6" {
		stride = 72
	}
	f.WritePointer(f.GetPosition("classes")+stride+normal, infoAt)
	return f
}

// NewTerrainFixture gives class 1 shared, independent, empty and damaged
// terrain entries. A partially overlapping class 0 table and opaque suffixes
// distinguish copying a native table from overwriting its neighbors.
func NewTerrainFixture(version string) *FixtureBuilder {
	var f *FixtureBuilder
	count, stride, normal, avoid := 65, 84, 56, 68
	switch version {
	case "FE6":
		f = NewMinimalFE6()
		count, stride, normal, avoid = 51, 72, 52, 56
	case "FE7U":
		f = NewMinimalFE7U()
	case "FE7J":
		f = NewMinimalFE7J()
	case "FE8U":
		f = NewMinimalFE8U()
	case "FE8J":
		f = NewMinimalFE8J()
	default:
		panic("unsupported fixture version")
	}
	base := f.GetPosition("classes")
	f.WriteU8(base+2*stride+4, 2)
	f.MarkPosition("terrain_class", base+stride)
	f.MarkPosition("terrain_normal_pointer", base+stride+normal)
	f.MarkPosition("terrain_avoid_pointer", base+stride+avoid)
	const movement, bonus = 0x320001, 0x321001
	f.MarkPosition("terrain_movement", movement)
	f.MarkPosition("terrain_bonus", bonus)
	raw := bytes.Repeat([]byte{
		7,
	}, count+4)
	raw[0], raw[1], raw[2], raw[3], raw[4], raw[12] = 0xFF, 1, 0, 0x80, 0xFE, 2
	copy(raw[count:], []byte{
		0xA1,
		0xB2,
		0xC3,
		0xD4,
	})
	f.WriteAt(movement, raw)
	raw = bytes.Repeat([]byte{
		0,
	}, count+4)
	raw[0], raw[12], raw[31] = 0xFE, 20, 30
	copy(raw[count:], []byte{
		0xE1,
		0xF2,
		0xA3,
		0xB4,
	})
	f.WriteAt(bonus, raw)
	f.WritePointer(base+normal, movement+1)
	for _, id := range []int{
		1,
		2,
	} {
		class := base + id*stride
		f.WritePointer(class+normal, movement)
		f.WritePointer(class+avoid, bonus)
		f.WritePointer(class+avoid+4, bonus)
		f.WritePointer(class+avoid+8, bonus)
		if version != "FE6" {
			f.WritePointer(class+normal+4, movement)
			f.WritePointer(class+normal+8, movement)
		}
	}
	// Other columns remain editable when these references are unavailable.
	f.WriteU32(base+stride+avoid+8, 0x03000000)
	if version != "FE6" {
		f.WriteU32(base+stride+normal+8, 0)
	}
	return f
}
