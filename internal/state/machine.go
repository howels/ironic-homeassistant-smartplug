package state

import (
	"fmt"
	"sync"
	"time"

	"github.com/howels/ironic-homeassistant-smart-plug/internal/power"
)

// Redfish ComputerSystem.PowerState values this proxy reports.
const (
	PowerOn     = "On"
	PowerOff    = "Off"
	PoweringOn  = "PoweringOn"
	PoweringOff = "PoweringOff"
)

// Timings are the delays between PowerState values.
// A zero Timings value passed as a non-nil pointer is honoured, so a delay
// can be set to zero. A nil pointer selects DefaultTimings.
type Timings struct {
	// PowerOn is how long PowerState stays PoweringOn after the plug is commanded on.
	PowerOn time.Duration
	// ForceOff is how long PowerState stays PoweringOff after the plug is commanded off.
	ForceOff time.Duration
	// GracefulShutdown is how long the plug stays on, and PowerState stays On,
	// after GracefulShutdown. The plug has no ACPI signal, so this delay is the
	// stand-in for an operating-system shutdown before mains are removed.
	GracefulShutdown time.Duration
	// CycleOff is how long the plug stays off during ForceRestart and PowerCycle
	// so an ATX supply can discharge before the next on.
	CycleOff time.Duration
	// GracefulRestart is how long the plug stays on after GracefulRestart while
	// PowerState is already Off. Current Ironic treats PoweringOff as power on,
	// so the proxy reports Off immediately and the conductor keeps waiting.
	GracefulRestart time.Duration
}

// DefaultTimings match a desktop PSU and a conductor poll.
func DefaultTimings() Timings {
	return Timings{
		PowerOn:          4 * time.Second,
		ForceOff:         2 * time.Second,
		GracefulShutdown: 30 * time.Second,
		CycleOff:         8 * time.Second,
		GracefulRestart:  20 * time.Second,
	}
}

// Snapshot is one published view of the host.
type Snapshot struct {
	Generation uint64
	HostLabel  string
	PowerState string
	PlugOn     bool
	ResetType  string
	InFlight   string
	Commanded  bool
	// MainsKnown is true after a smart-plug reading has arrived.
	// MainsOn is that reading. It is the contact state, not the command.
	MainsKnown bool
	MainsOn    bool
	Boot       BootOverride
}

// Publisher receives every snapshot. Publish is called without the machine lock.
type Publisher interface {
	Publish(Snapshot)
}

// ApplyResult describes a Reset that did not start a new transition.
type ApplyResult struct {
	NoOp       bool
	InProgress bool
}

// Options configures a Machine.
type Options struct {
	HostLabel string
	Timings   *Timings
	Clock     Clock
	Publisher Publisher
}

// Machine is the host power state machine.
type Machine struct {
	mu        sync.Mutex
	host      string
	timings   Timings
	clock     Clock
	publisher Publisher

	seq       uint64
	power     string
	plug      bool
	resetType string
	inflight  string
	commanded bool
	plugKnown bool
	observed  bool
	boot      BootOverride
	actionGen uint64
	timer     Timer
}

// New returns a machine that reports Off and has not yet commanded the plug.
func New(opts Options) *Machine {
	timings := DefaultTimings()
	if opts.Timings != nil {
		timings = *opts.Timings
	}
	clock := opts.Clock
	if clock == nil {
		clock = realClock{}
	}
	return &Machine{
		host:      opts.HostLabel,
		timings:   timings,
		clock:     clock,
		publisher: opts.Publisher,
		power:     PowerOff,
		boot:      DefaultBoot(),
	}
}

// SetPublisher attaches the MQTT bridge after both objects exist.
func (m *Machine) SetPublisher(p Publisher) {
	m.mu.Lock()
	m.publisher = p
	m.mu.Unlock()
}

// Snapshot returns the current view.
func (m *Machine) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

// HostLabel returns the host label used in MQTT device names.
func (m *Machine) HostLabel() string {
	return m.host
}

// Apply starts the transition for a Redfish ResetType.
func (m *Machine) Apply(resetType string) (ApplyResult, error) {
	action, err := power.MapResetType(resetType)
	if err != nil {
		return ApplyResult{}, err
	}

	m.mu.Lock()
	if m.inflight == action.Name {
		m.commanded = true
		m.mu.Unlock()
		return ApplyResult{InProgress: true}, nil
	}
	if m.noopLocked(action.Name) {
		m.commanded = true
		m.resetType = action.ResetType
		snap := m.bumpLocked()
		pub := m.publisher
		m.mu.Unlock()
		publish(pub, snap)
		return ApplyResult{NoOp: true}, nil
	}

	steps := plan(action, m.power, m.timings)
	if len(steps) == 0 {
		m.mu.Unlock()
		return ApplyResult{}, fmt.Errorf("no transition for %s", action.Name)
	}

	m.actionGen++
	gen := m.actionGen
	m.stopTimerLocked()
	m.commanded = true
	m.resetType = action.ResetType
	m.inflight = action.Name
	m.applyStepLocked(steps[0])
	if len(steps) == 1 {
		m.inflight = ""
	}
	snap := m.bumpLocked()
	pub := m.publisher
	m.mu.Unlock()

	publish(pub, snap)
	if len(steps) > 1 {
		m.schedule(gen, steps, 1)
	}
	return ApplyResult{}, nil
}

// SetBoot records a partial ComputerSystem.Boot patch.
// A nil field leaves the stored value unchanged.
func (m *Machine) SetBoot(enabled, mode, target *string) (BootOverride, error) {
	m.mu.Lock()
	next := m.boot
	if enabled != nil {
		next.Enabled = *enabled
	}
	if mode != nil {
		next.Mode = *mode
	}
	if target != nil {
		next.Target = *target
	}
	if err := validateBoot(next); err != nil {
		m.mu.Unlock()
		return BootOverride{}, err
	}
	m.boot = next
	snap := m.bumpLocked()
	pub := m.publisher
	m.mu.Unlock()
	publish(pub, snap)
	return snap.Boot, nil
}

// ObservePlug records the smart plug contact published by Home Assistant.
//
// A repeated reading is ignored. A reading that still shows the previous
// contact, after a command has asked for the other one, is ignored: the plug
// has not moved yet, and the power timer keeps running. A reading that
// matches the command confirms the move and does not restart that timer.
//
// A reading that changes after the contact and the command matched is an
// external change. The proxy cancels its timer and follows the contact. It
// does not command the plug back. Power loss reports Off immediately.
// Mains applied to a machine that is not On report PoweringOn, then On, and
// a Once boot override is cleared when On is reached. The first reading, before
// any command, reports On immediately when mains are already present, because
// that host has already left reset.
func (m *Machine) ObservePlug(on bool) {
	m.mu.Lock()
	if m.plugKnown && m.observed == on {
		m.mu.Unlock()
		return
	}
	prevKnown := m.plugKnown
	prev := m.observed
	m.plugKnown = true
	m.observed = on

	var snap Snapshot
	var gen uint64
	var steps []step
	switch {
	case !m.commanded:
		snap, gen, steps = m.adoptMainsLocked(on, false)
	case on == m.plug:
		m.mu.Unlock()
		return
	case !prevKnown || prev != m.plug:
		m.mu.Unlock()
		return
	default:
		snap, gen, steps = m.adoptMainsLocked(on, true)
	}
	pub := m.publisher
	m.mu.Unlock()
	publish(pub, snap)
	if len(steps) > 1 {
		m.schedule(gen, steps, 1)
	}
}

// adoptMainsLocked follows an observed contact. freshBoot is false for the
// first reading: mains that are already present report On with no power-on delay.
func (m *Machine) adoptMainsLocked(on bool, freshBoot bool) (Snapshot, uint64, []step) {
	m.actionGen++
	gen := m.actionGen
	m.stopTimerLocked()
	m.commanded = true
	m.inflight = ""
	if !on {
		m.power = PowerOff
		m.plug = false
		return m.bumpLocked(), gen, nil
	}
	if !freshBoot || m.power == PowerOn {
		m.power = PowerOn
		m.plug = true
		return m.bumpLocked(), gen, nil
	}
	steps := onSteps(m.timings)
	m.inflight = "power_on"
	m.applyStepLocked(steps[0])
	if len(steps) == 1 {
		m.inflight = ""
	}
	return m.bumpLocked(), gen, steps
}

// Stop cancels a running transition. The last published state is left as it is.
func (m *Machine) Stop() {
	m.mu.Lock()
	m.actionGen++
	m.stopTimerLocked()
	m.inflight = ""
	m.mu.Unlock()
}

func (m *Machine) noopLocked(name string) bool {
	switch name {
	case "power_on":
		return m.power == PowerOn
	case "power_off", "power_shutdown":
		return m.power == PowerOff
	default:
		return false
	}
}

func (m *Machine) stopTimerLocked() {
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
}

func (m *Machine) applyStepLocked(st step) {
	m.power = st.power
	m.plug = st.plug
	if st.consumeBoot && m.boot.Enabled == "Once" {
		m.boot.Enabled = "Disabled"
		m.boot.Target = "None"
	}
}

func (m *Machine) bumpLocked() Snapshot {
	m.seq++
	return m.snapshotLocked()
}

func (m *Machine) snapshotLocked() Snapshot {
	return Snapshot{
		Generation: m.seq,
		HostLabel:  m.host,
		PowerState: m.power,
		PlugOn:     m.plug,
		ResetType:  m.resetType,
		InFlight:   m.inflight,
		Commanded:  m.commanded,
		MainsKnown: m.plugKnown,
		MainsOn:    m.observed,
		Boot:       m.boot,
	}
}

func publish(pub Publisher, snap Snapshot) {
	if pub != nil {
		pub.Publish(snap)
	}
}

type step struct {
	power       string
	plug        bool
	wait        time.Duration
	consumeBoot bool
}

func (m *Machine) schedule(gen uint64, steps []step, index int) {
	if index >= len(steps) {
		return
	}
	st := steps[index]
	last := index == len(steps)-1
	delay := st.wait
	if delay < 0 {
		delay = 0
	}

	m.mu.Lock()
	if m.actionGen != gen {
		m.mu.Unlock()
		return
	}
	m.timer = m.clock.AfterFunc(delay, func() {
		m.mu.Lock()
		if m.actionGen != gen {
			m.mu.Unlock()
			return
		}
		m.applyStepLocked(st)
		if last {
			m.inflight = ""
			m.timer = nil
		}
		snap := m.bumpLocked()
		pub := m.publisher
		m.mu.Unlock()
		publish(pub, snap)
		if !last {
			m.schedule(gen, steps, index+1)
		}
	})
	m.mu.Unlock()
}

func plan(action power.Action, current string, t Timings) []step {
	switch action.Name {
	case "power_on":
		return onSteps(t)
	case "power_off":
		return offSteps(t)
	case "power_shutdown":
		return gracefulOffSteps(t)
	case "power_cycle":
		if current == PowerOff {
			return onSteps(t)
		}
		return cycleSteps(t, 0)
	case "power_graceful_restart":
		if current == PowerOff {
			return onSteps(t)
		}
		return cycleSteps(t, t.GracefulRestart)
	default:
		return nil
	}
}

func onSteps(t Timings) []step {
	return []step{
		{power: PoweringOn, plug: true},
		{power: PowerOn, plug: true, wait: t.PowerOn, consumeBoot: true},
	}
}

func offSteps(t Timings) []step {
	return []step{
		{power: PoweringOff, plug: false},
		{power: PowerOff, plug: false, wait: t.ForceOff},
	}
}

func gracefulOffSteps(t Timings) []step {
	return []step{
		{power: PowerOn, plug: true},
		{power: PoweringOff, plug: false, wait: t.GracefulShutdown},
		{power: PowerOff, plug: false, wait: t.ForceOff},
	}
}

// cycleSteps builds a restart. graceful is the time the plug stays on while
// PowerState is already Off. Zero means the plug opens immediately.
func cycleSteps(t Timings, graceful time.Duration) []step {
	var steps []step
	if graceful > 0 {
		steps = append(steps,
			step{power: PowerOff, plug: true},
			step{power: PowerOff, plug: false, wait: graceful},
		)
	} else {
		steps = append(steps, step{power: PowerOff, plug: false})
	}
	steps = append(steps,
		step{power: PoweringOn, plug: true, wait: t.CycleOff},
		step{power: PowerOn, plug: true, wait: t.PowerOn, consumeBoot: true},
	)
	return steps
}
