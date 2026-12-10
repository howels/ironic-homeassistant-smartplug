package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/howels/ironic-homeassistant-smart-plug/internal/state"
)

// Options configures a Bridge.
type Options struct {
	Machine         *state.Machine
	Broker          string
	Port            int
	Username        string
	Password        string
	TopicPrefix     string
	DiscoveryPrefix string
	ExternalURL     string
	Version         string
	Logger          *slog.Logger
}

// Bridge publishes retained discovery and power state for one host.
type Bridge struct {
	machine     *state.Machine
	names       Names
	externalURL string
	version     string
	broker      string
	port        int
	username    string
	password    string
	logger      *slog.Logger

	mu     sync.Mutex
	pubMu  sync.Mutex
	client paho.Client
	last   state.Snapshot
}

// New prepares a bridge. Run connects it.
func New(opts Options) *Bridge {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	if opts.Port == 0 {
		opts.Port = 1883
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	host := ""
	var last state.Snapshot
	if opts.Machine != nil {
		host = opts.Machine.HostLabel()
		last = opts.Machine.Snapshot()
	}
	return &Bridge{
		machine:     opts.Machine,
		names:       NamesFor(host, opts.TopicPrefix, opts.DiscoveryPrefix),
		externalURL: opts.ExternalURL,
		version:     opts.Version,
		broker:      opts.Broker,
		port:        opts.Port,
		username:    opts.Username,
		password:    opts.Password,
		logger:      opts.Logger,
		last:        last,
	}
}

// Names returns the MQTT identifiers this bridge publishes.
func (b *Bridge) Names() Names {
	return b.names
}

// Publish records snap and writes it when the broker is connected.
// A snapshot older than one already published is ignored.
// The switch topic is written only after a Redfish reset has commanded the plug,
// so a process start does not overwrite the retained mains state.
func (b *Bridge) Publish(snap state.Snapshot) {
	b.mu.Lock()
	if snap.Generation < b.last.Generation {
		b.mu.Unlock()
		return
	}
	b.last = snap
	client := b.client
	b.mu.Unlock()
	b.send(client, snap)
}

// Run connects and retries until ctx is cancelled.
// After the first connection, the client reconnects on its own.
func (b *Bridge) Run(ctx context.Context) error {
	backoff := time.Second
	for {
		err := b.connect()
		if err == nil {
			b.logger.Info("mqtt connected",
				"broker", b.broker,
				"device", b.names.DeviceID,
				"switch", b.names.SwitchEntityID,
			)
			<-ctx.Done()
			b.disconnect()
			return nil
		}
		b.logger.Warn("mqtt connect failed", "error", err, "retry_in", backoff.String())
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (b *Bridge) connect() error {
	opts := paho.NewClientOptions().
		AddBroker(fmt.Sprintf("tcp://%s:%d", b.broker, b.port)).
		SetClientID(b.names.ClientID).
		SetAutoReconnect(true).
		SetResumeSubs(true).
		SetCleanSession(false).
		SetOrderMatters(false).
		SetConnectRetry(false).
		SetKeepAlive(30*time.Second).
		SetPingTimeout(10*time.Second).
		SetOnConnectHandler(func(c paho.Client) {
			b.mu.Lock()
			b.client = c
			b.mu.Unlock()
			// OnConnect runs on the client's network goroutine. Publish().Wait
			// on that goroutine deadlocks, so the subscribe and retained
			// writes run on their own goroutine.
			go b.onConnect(c)
		}).
		SetConnectionLostHandler(func(_ paho.Client, err error) {
			b.logger.Warn("mqtt disconnected", "error", err)
		}).
		SetWill(b.names.AvailabilityTopic, offline, 1, true)

	if b.username != "" {
		opts.SetUsername(b.username)
		opts.SetPassword(b.password)
	}

	client := paho.NewClient(opts)
	token := client.Connect()
	if !token.WaitTimeout(15 * time.Second) {
		client.Disconnect(100)
		return fmt.Errorf("mqtt connect to %s:%d timed out", b.broker, b.port)
	}
	if err := token.Error(); err != nil {
		client.Disconnect(100)
		return fmt.Errorf("mqtt connect: %w", err)
	}
	return nil
}

func (b *Bridge) disconnect() {
	b.mu.Lock()
	client := b.client
	b.client = nil
	b.mu.Unlock()
	if client == nil || !client.IsConnected() {
		return
	}
	_ = publish(client, b.names.AvailabilityTopic, offline, true)
	client.Disconnect(250)
}

func (b *Bridge) onConnect(client paho.Client) {
	b.subscribe(client, b.names.CommandTopic, b.handleSwitchSet)
	b.subscribe(client, b.names.MainsTopic, b.handleMains)
	b.subscribe(client, b.names.HAStatusTopic, b.handleHAStatus)
	b.publishDiscovery(client)
	if err := publish(client, b.names.AvailabilityTopic, online, true); err != nil {
		b.logger.Warn("mqtt publish failed", "topic", b.names.AvailabilityTopic, "error", err)
	}

	snap := b.last
	if b.machine != nil {
		snap = b.machine.Snapshot()
	}
	b.mu.Lock()
	if snap.Generation >= b.last.Generation {
		b.last = snap
	} else {
		snap = b.last
	}
	b.mu.Unlock()
	b.send(client, snap)
}

func (b *Bridge) subscribe(client paho.Client, topic string, handler paho.MessageHandler) {
	token := client.Subscribe(topic, 1, handler)
	if !token.WaitTimeout(10 * time.Second) {
		b.logger.Error("mqtt subscribe timed out", "topic", topic)
		return
	}
	if err := token.Error(); err != nil {
		b.logger.Error("mqtt subscribe failed", "topic", topic, "error", err)
	}
}

func (b *Bridge) handleHAStatus(_ paho.Client, msg paho.Message) {
	if string(msg.Payload()) != online {
		return
	}
	b.mu.Lock()
	client := b.client
	snap := b.last
	b.mu.Unlock()
	if client == nil {
		return
	}
	go func() {
		b.publishDiscovery(client)
		b.send(client, snap)
	}()
}

func (b *Bridge) handleMains(_ paho.Client, msg paho.Message) {
	on, ok := parseMains(string(msg.Payload()))
	if !ok {
		b.logger.Warn("mqtt mains reading ignored", "payload", string(msg.Payload()))
		return
	}
	machine := b.machine
	if machine == nil {
		return
	}
	go machine.ObservePlug(on)
}

func (b *Bridge) handleSwitchSet(_ paho.Client, msg paho.Message) {
	reset, ok := commandToReset(string(msg.Payload()))
	if !ok {
		b.logger.Warn("mqtt switch command ignored", "payload", string(msg.Payload()))
		return
	}
	machine := b.machine
	if machine == nil {
		return
	}
	go func() {
		if _, err := machine.Apply(reset); err != nil {
			b.logger.Warn("mqtt switch command rejected", "error", err, "reset_type", reset)
		}
	}()
}

func (b *Bridge) publishDiscovery(client paho.Client) {
	if err := publishJSON(client, b.names.DiscoverySwitch, b.names.SwitchDiscovery(b.version, b.externalURL), true); err != nil {
		b.logger.Warn("mqtt publish failed", "topic", b.names.DiscoverySwitch, "error", err)
	}
	if err := publishJSON(client, b.names.DiscoverySensor, b.names.SensorDiscovery(b.version, b.externalURL), true); err != nil {
		b.logger.Warn("mqtt publish failed", "topic", b.names.DiscoverySensor, "error", err)
	}
	if err := publishJSON(client, b.names.DiscoveryMains, b.names.MainsDiscovery(b.version, b.externalURL), true); err != nil {
		b.logger.Warn("mqtt publish failed", "topic", b.names.DiscoveryMains, "error", err)
	}
}

// send writes snap unless a newer snapshot has already been stored.
// pubMu keeps an older publish from finishing after a newer one.
func (b *Bridge) send(client paho.Client, snap state.Snapshot) {
	if client == nil || !client.IsConnected() {
		return
	}
	b.pubMu.Lock()
	defer b.pubMu.Unlock()
	b.mu.Lock()
	stale := snap.Generation < b.last.Generation
	b.mu.Unlock()
	if stale {
		return
	}
	b.write(client, snap)
}

func (b *Bridge) write(client paho.Client, snap state.Snapshot) {
	if snap.Commanded {
		if err := publish(client, b.names.StateTopic, plugPayload(snap.PlugOn), true); err != nil {
			b.logger.Warn("mqtt publish failed", "topic", b.names.StateTopic, "error", err)
		}
	}
	if err := publish(client, b.names.SensorStateTopic, snap.PowerState, true); err != nil {
		b.logger.Warn("mqtt publish failed", "topic", b.names.SensorStateTopic, "error", err)
	}
	if err := publishJSON(client, b.names.AttributesTopic, map[string]any{
		"host_label":       snap.HostLabel,
		"power_state":      snap.PowerState,
		"reset_type":       snap.ResetType,
		"plug_on":          snap.PlugOn,
		"mains_on":         snap.MainsOn,
		"mains_known":      snap.MainsKnown,
		"plug_state_topic": b.names.MainsTopic,
		"external_url":     b.externalURL,
		"boot_enabled":     snap.Boot.Enabled,
		"boot_mode":        snap.Boot.Mode,
		"boot_target":      snap.Boot.Target,
		"commanded":        snap.Commanded,
	}, true); err != nil {
		b.logger.Warn("mqtt publish failed", "topic", b.names.AttributesTopic, "error", err)
	}
}

func publish(client paho.Client, topic, payload string, retain bool) error {
	if client == nil || !client.IsConnected() {
		return fmt.Errorf("mqtt not connected")
	}
	token := client.Publish(topic, 1, retain, payload)
	if !token.WaitTimeout(10 * time.Second) {
		return fmt.Errorf("mqtt publish to %s timed out", topic)
	}
	return token.Error()
}

func publishJSON(client paho.Client, topic string, payload any, retain bool) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return publish(client, topic, string(data), retain)
}
