package snmp

import (
	"testing"
	"time"
)

func TestPortErrorsFlapsAndLicenses(t *testing.T) {
	f, st := Fortigate(), &pollState{}
	f.set(oidIfInErr+".1", int64(10))
	f.set(oidIfOutErr+".1", int64(0))
	f.set(oidIfInDisc+".1", int64(4))
	f.set(oidIfOutDisc+".1", int64(0))
	f.set(oidIfLastChg+".1", int64(60000)) // went up 600 s after the agent started
	f.set(oidFgLicDesc+".1", []byte("Webfilter"))
	f.set(oidFgLicExp+".1", []byte("Sun Feb 10 21:00:00 2030"))
	f.set(oidFgLicDesc+".2", []byte("Firmware & General Updates"))
	f.set(oidFgLicExp+".2", []byte(""))
	t0 := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	h, err := poll(f, st, t0)
	if err != nil {
		t.Fatal(err)
	}
	w := ifByName(h, "wan1")
	if w.Err != -1 || w.Changed != t0.Unix()-3000 {
		t.Errorf("first poll: err %v changed %v", w.Err, w.Changed)
	}
	if len(h.Lics) != 2 || h.Lics[0].Name != "Webfilter" || h.Lics[1].Expires != 0 {
		t.Fatalf("licenses: %+v", h.Lics)
	}
	if got := time.Unix(h.Lics[0].Expires, 0).Local(); got.Year() != 2030 || got.Month() != time.February || got.Day() != 10 {
		t.Errorf("expiry read as %v", got)
	}

	// A minute later: 30 more errors, 6 more drops, and internal1 went down.
	f.set(oidIfInErr+".1", int64(40))
	f.set(oidIfInDisc+".1", int64(10))
	f.set(oidIfOper+".2", int64(2))
	f.set(OidSysUpTime, int64(366000))
	h, _ = poll(f, st, t0.Add(time.Minute))
	w = ifByName(h, "wan1")
	if w.Err != 30 || w.Disc != 6 {
		t.Errorf("per minute: err %v disc %v", w.Err, w.Disc)
	}
	if i := ifByName(h, "internal1"); i.Flaps != 1 || i.Up {
		t.Errorf("internal1: %+v", i)
	}
	// Back up, then a counter reset gives no number rather than a wrong one.
	f.set(oidIfOper+".2", int64(1))
	f.set(oidIfInErr+".1", int64(0))
	f.set(OidSysUpTime, int64(372000))
	h, _ = poll(f, st, t0.Add(2*time.Minute))
	if i := ifByName(h, "internal1"); i.Flaps != 2 {
		t.Errorf("internal1 flaps: %d", i.Flaps)
	}
	if w = ifByName(h, "wan1"); w.Err != -1 {
		t.Errorf("after a reset: %v", w.Err)
	}
	// A day later the old flaps no longer count.
	f.set(OidSysUpTime, int64(372000+86400*100))
	h, _ = poll(f, st, t0.Add(25*time.Hour))
	if i := ifByName(h, "internal1"); i.Flaps != 0 {
		t.Errorf("internal1 flaps a day later: %d", i.Flaps)
	}
}

func TestExpiryTime(t *testing.T) {
	for in, ok := range map[string]bool{"Sun Feb 10 21:00:00 2030": true, "Mon Jan  5 00:00:00 2027": true, "2027-03-31": true, "": false, "never": false} {
		if got := ExpiryTime(in) != 0; got != ok {
			t.Errorf("%q: %v", in, got)
		}
	}
}

func TestHardware(t *testing.T) {
	f := Fortigate()
	f.set(oidEntClass+".1", int64(3))
	f.set(oidEntModel+".1", []byte("FGT60F"))
	f.set(oidEntSerial+".1", []byte("ignored-by-fnSysSerial"))
	f.set(oidFnSerial, []byte("FGT60FTK2009XXXX\n"))
	f.set(oidFgVersion, []byte("v7.2.8,build1639,240313 (GA.M)"))
	h, err := poll(f, &pollState{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if h.Hw == nil || *h.Hw != (Hardware{Serial: "FGT60FTK2009XXXX", Model: "FGT60F", Firmware: "v7.2.8"}) {
		t.Errorf("fortigate hardware: %+v", h.Hw)
	}
	// A device with no ENTITY-MIB: the firmware comes from sysDescr.
	hw := hardware(&FakeAgent{Vals: map[string]any{}}, "cisco", "Cisco IOS Software, C2960X Software (C2960X-UNIVERSALK9-M), Version 15.2(7)E8, RELEASE SOFTWARE (fc3)")
	if hw.Firmware != "15.2(7)E8" || hw.Serial != "" {
		t.Errorf("from sysDescr: %+v", hw)
	}
}
