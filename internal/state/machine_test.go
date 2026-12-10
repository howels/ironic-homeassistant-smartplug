package state

import (
	"testing"
	"time"
)

func testMachine(t *testing.T) (*Machine, *FakeClock) {
	t.Helper()
	clk := NewFakeClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	timings := DefaultTimings()
	m := New(Options{HostLabel: "host-a", Timings: &timings, Clock: clk})
	return m, clk
}

func TestPowerOnReachesOnAndConsumesOnceBoot(t *testing.T) {
	m, clk := testMachine(t)
	enabled, mode, target := "Once", "UEFI", "Pxe"
	if _, err := m.SetBoot(&enabled, &mode, &target); err != nil {
		t.Fatal(err)
	}

	res, err := m.Apply("On")
	if err != nil {
		t.Fatal(err)
	}
	if res.NoOp || res.InProgress {
		t.Fatalf("result = %+v", res)
	}
	snap := m.Snapshot()
	if snap.PowerState != PoweringOn || !snap.PlugOn || !snap.Commanded {
		t.Fatalf("after On: %+v", snap)
	}
	if snap.Boot.Target != "Pxe" {
		t.Fatalf("boot consumed before On: %+v", snap.Boot)
	}

	clk.Advance(3 * time.Second)
	if m.Snapshot().PowerState != PoweringOn {
		t.Fatal("power-on delay elapsed early")
	}
	clk.Advance(1 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PowerOn || !snap.PlugOn || snap.InFlight != "" {
		t.Fatalf("settled: %+v", snap)
	}
	if snap.Boot.Enabled != "Disabled" || snap.Boot.Target != "None" || snap.Boot.Mode != "UEFI" {
		t.Fatalf("once boot = %+v", snap.Boot)
	}
}

func TestPowerOnWhileOnIsNoOp(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	res, err := m.Apply("ForceOn")
	if err != nil {
		t.Fatal(err)
	}
	if !res.NoOp {
		t.Fatal("expected no-op")
	}
	if m.Snapshot().PowerState != PowerOn {
		t.Fatal(m.Snapshot().PowerState)
	}
}

func TestInProgressDoesNotRestartTimer(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(3 * time.Second)
	res, err := m.Apply("On")
	if err != nil {
		t.Fatal(err)
	}
	if !res.InProgress {
		t.Fatal("expected in-progress")
	}
	clk.Advance(1 * time.Second)
	if m.Snapshot().PowerState != PowerOn {
		t.Fatal("duplicate On restarted the power-on timer")
	}
}

func TestForceOff(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	if _, err := m.Apply("ForceOff"); err != nil {
		t.Fatal(err)
	}
	snap := m.Snapshot()
	if snap.PowerState != PoweringOff || snap.PlugOn {
		t.Fatalf("force off start: %+v", snap)
	}
	clk.Advance(2 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PowerOff || snap.PlugOn {
		t.Fatalf("force off end: %+v", snap)
	}
	res, err := m.Apply("ForceOff")
	if err != nil || !res.NoOp {
		t.Fatalf("second ForceOff = %+v %v", res, err)
	}
}

func TestForceRestartCyclesWhenOn(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)

	res, err := m.Apply("ForceRestart")
	if err != nil {
		t.Fatal(err)
	}
	if res.NoOp {
		t.Fatal("restart while on must cycle the plug")
	}
	snap := m.Snapshot()
	if snap.PowerState != PowerOff || snap.PlugOn {
		t.Fatalf("cycle start: %+v", snap)
	}
	clk.Advance(8 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PoweringOn || !snap.PlugOn {
		t.Fatalf("after off dwell: %+v", snap)
	}
	clk.Advance(4 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PowerOn || !snap.PlugOn || snap.InFlight != "" {
		t.Fatalf("cycle end: %+v", snap)
	}
}

func TestPowerCycleFromOffPowersOn(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("PowerCycle"); err != nil {
		t.Fatal(err)
	}
	if m.Snapshot().PowerState != PoweringOn || !m.Snapshot().PlugOn {
		t.Fatalf("%+v", m.Snapshot())
	}
	clk.Advance(4 * time.Second)
	if m.Snapshot().PowerState != PowerOn {
		t.Fatal(m.Snapshot().PowerState)
	}
}

func TestGracefulShutdownKeepsPlugOnThenCuts(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	if _, err := m.Apply("GracefulShutdown"); err != nil {
		t.Fatal(err)
	}
	snap := m.Snapshot()
	if snap.PowerState != PowerOn || !snap.PlugOn {
		t.Fatalf("grace start: %+v", snap)
	}
	clk.Advance(30 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PoweringOff || snap.PlugOn {
		t.Fatalf("after grace: %+v", snap)
	}
	clk.Advance(2 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PowerOff || snap.PlugOn {
		t.Fatalf("shutdown end: %+v", snap)
	}
}

func TestGracefulRestartReportsOffWhilePlugStaysOn(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	if _, err := m.Apply("GracefulRestart"); err != nil {
		t.Fatal(err)
	}
	snap := m.Snapshot()
	if snap.PowerState != PowerOff || !snap.PlugOn {
		t.Fatalf("graceful restart start: %+v", snap)
	}
	clk.Advance(20 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PowerOff || snap.PlugOn {
		t.Fatalf("after graceful delay: %+v", snap)
	}
	clk.Advance(8 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PoweringOn || !snap.PlugOn {
		t.Fatalf("powering on: %+v", snap)
	}
	clk.Advance(4 * time.Second)
	if m.Snapshot().PowerState != PowerOn {
		t.Fatal(m.Snapshot().PowerState)
	}
}

func TestForceOffSupersedesGracefulShutdown(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	if _, err := m.Apply("GracefulShutdown"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(1 * time.Second)
	if _, err := m.Apply("ForceOff"); err != nil {
		t.Fatal(err)
	}
	snap := m.Snapshot()
	if snap.PowerState != PoweringOff || snap.PlugOn {
		t.Fatalf("superseded: %+v", snap)
	}
	clk.Advance(2 * time.Second)
	if m.Snapshot().PowerState != PowerOff {
		t.Fatal(m.Snapshot().PowerState)
	}
	clk.Advance(time.Hour)
	snap = m.Snapshot()
	if snap.PowerState != PowerOff || snap.PlugOn {
		t.Fatalf("graceful timer fired after supersede: %+v", snap)
	}
}

func TestContinuousBootSurvivesPowerOn(t *testing.T) {
	m, clk := testMachine(t)
	enabled, mode, target := "Continuous", "Legacy", "Hdd"
	if _, err := m.SetBoot(&enabled, &mode, &target); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	boot := m.Snapshot().Boot
	if boot.Enabled != "Continuous" || boot.Target != "Hdd" || boot.Mode != "Legacy" {
		t.Fatalf("%+v", boot)
	}
}

func TestRejectBadBoot(t *testing.T) {
	m, _ := testMachine(t)
	bad := "Sideways"
	if _, err := m.SetBoot(nil, &bad, nil); err == nil {
		t.Fatal("expected mode error")
	}
	if m.Snapshot().Boot.Mode != "UEFI" {
		t.Fatal("invalid mode was stored")
	}
}

type recordPublisher struct {
	n    int
	last Snapshot
}

func (p *recordPublisher) Publish(s Snapshot) {
	p.n++
	p.last = s
}

func TestObserveStartupOnReportsOnWithoutDelay(t *testing.T) {
	m, clk := testMachine(t)
	enabled, mode, target := "Once", "UEFI", "Pxe"
	if _, err := m.SetBoot(&enabled, &mode, &target); err != nil {
		t.Fatal(err)
	}
	pub := &recordPublisher{}
	m.SetPublisher(pub)
	m.ObservePlug(true)
	snap := m.Snapshot()
	if !snap.Commanded || !snap.PlugOn || snap.PowerState != PowerOn || !snap.MainsKnown || !snap.MainsOn {
		t.Fatalf("startup mains: %+v", snap)
	}
	if snap.Boot.Enabled != "Once" || snap.Boot.Target != "Pxe" {
		t.Fatalf("startup consumed boot: %+v", snap.Boot)
	}
	if pub.n != 1 {
		t.Fatal(pub.n)
	}
	clk.Advance(time.Hour)
	if m.Snapshot().PowerState != PowerOn {
		t.Fatal("startup On started a timer")
	}
}

func TestObserveLagDoesNotCancelCommand(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	pub := &recordPublisher{}
	m.SetPublisher(pub)
	m.ObservePlug(false)
	if pub.n != 0 {
		t.Fatal("lag published a command")
	}
	if m.Snapshot().PowerState != PoweringOn || !m.Snapshot().PlugOn {
		t.Fatalf("lag changed the command: %+v", m.Snapshot())
	}
	clk.Advance(4 * time.Second)
	if m.Snapshot().PowerState != PowerOn {
		t.Fatal(m.Snapshot().PowerState)
	}
	published := pub.n
	m.ObservePlug(true)
	if pub.n != published {
		t.Fatal("confirmation published a command")
	}
}

func TestObservePowerLossCancelsGracefulShutdown(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	if _, err := m.Apply("GracefulShutdown"); err != nil {
		t.Fatal(err)
	}
	m.ObservePlug(true)
	pub := &recordPublisher{}
	m.SetPublisher(pub)
	m.ObservePlug(false)
	snap := m.Snapshot()
	if snap.PowerState != PowerOff || snap.PlugOn || snap.InFlight != "" || !snap.Commanded {
		t.Fatalf("power loss: %+v", snap)
	}
	if pub.n != 1 || pub.last.PlugOn {
		t.Fatalf("published %+v n=%d", pub.last, pub.n)
	}
	clk.Advance(time.Hour)
	snap = m.Snapshot()
	if snap.PowerState != PowerOff || snap.PlugOn {
		t.Fatalf("graceful timer fired after power loss: %+v", snap)
	}
}

func TestObserveMainsAppliedConsumesOnceBoot(t *testing.T) {
	m, clk := testMachine(t)
	m.ObservePlug(false)
	enabled, mode, target := "Once", "UEFI", "Pxe"
	if _, err := m.SetBoot(&enabled, &mode, &target); err != nil {
		t.Fatal(err)
	}
	m.ObservePlug(true)
	snap := m.Snapshot()
	if snap.PowerState != PoweringOn || !snap.PlugOn || snap.Boot.Target != "Pxe" {
		t.Fatalf("external on: %+v", snap)
	}
	clk.Advance(4 * time.Second)
	snap = m.Snapshot()
	if snap.PowerState != PowerOn || snap.Boot.Enabled != "Disabled" || snap.Boot.Target != "None" {
		t.Fatalf("external on settled: %+v boot %+v", snap, snap.Boot)
	}
}

func TestObserveDuringCycleCancelsOldTimer(t *testing.T) {
	m, clk := testMachine(t)
	if _, err := m.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)
	if _, err := m.Apply("ForceRestart"); err != nil {
		t.Fatal(err)
	}
	m.ObservePlug(false)
	m.ObservePlug(true)
	if m.Snapshot().PowerState != PoweringOn || !m.Snapshot().PlugOn {
		t.Fatalf("%+v", m.Snapshot())
	}
	clk.Advance(4 * time.Second)
	if m.Snapshot().PowerState != PowerOn {
		t.Fatal(m.Snapshot().PowerState)
	}
	clk.Advance(8 * time.Second)
	snap := m.Snapshot()
	if snap.PowerState != PowerOn || !snap.PlugOn || snap.InFlight != "" {
		t.Fatalf("old cycle fired: %+v", snap)
	}
}

func TestStartupDoesNotCommandPlug(t *testing.T) {
	m, _ := testMachine(t)
	snap := m.Snapshot()
	if snap.Commanded || snap.PlugOn || snap.PowerState != PowerOff {
		t.Fatalf("%+v", snap)
	}
}
