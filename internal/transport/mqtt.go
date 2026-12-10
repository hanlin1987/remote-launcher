package transport

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/local/remote-launcher/internal/model"
	"github.com/local/remote-launcher/internal/security"
)

type MQTT struct {
	broker   string
	verifier *security.Verifier

	mu       sync.Mutex
	client   mqtt.Client
	cmdTopic string
	stTopic  string
	sttTopic string
	onStatus StatusFunc
}

func NewMQTT(broker string, verifier *security.Verifier) *MQTT {
	return &MQTT{broker: broker, verifier: verifier}
}

func (m *MQTT) Start(ctx context.Context, hostID string, handler Handler, onStatus StatusFunc) error {
	cmdTopic, stTopic, sttTopic := Topics(hostID)
	m.cmdTopic, m.stTopic, m.sttTopic = cmdTopic, stTopic, sttTopic
	m.onStatus = onStatus

	will, _ := json.Marshal(model.StatusEvent{Status: "offline", TS: time.Now().Unix()})
	opts := mqtt.NewClientOptions().
		AddBroker(m.broker).
		SetClientID("rl-win-" + hostID).
		SetCleanSession(true).
		SetAutoReconnect(true).
		SetMaxReconnectInterval(10 * time.Second).
		SetKeepAlive(30 * time.Second).
		SetConnectTimeout(10 * time.Second).
		SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12}).
		SetWill(sttTopic, string(will), 1, true)

	opts.SetOnConnectHandler(func(c mqtt.Client) {
		_ = m.PublishStatus("online")
		if m.onStatus != nil {
			m.onStatus("online")
		}
	})
	opts.SetConnectionLostHandler(func(c mqtt.Client, err error) {
		if m.onStatus != nil {
			m.onStatus("offline")
		}
	})

	client := mqtt.NewClient(opts)
	m.mu.Lock()
	m.client = client
	m.mu.Unlock()

	tok := client.Connect()
	tok.Wait()
	if tok.Error() != nil {
		return tok.Error()
	}

	tok = client.Subscribe(cmdTopic, 1, func(c mqtt.Client, msg mqtt.Message) {
		var cmd model.Command
		if err := json.Unmarshal(msg.Payload(), &cmd); err != nil {
			return
		}
		if m.verifier != nil {
			if err := m.verifier.Verify(cmd); err != nil {
				return
			}
		}
		ev := handler(cmd)
		if ev != nil {
			_ = m.PublishState(*ev)
		}
	})
	tok.Wait()
	if tok.Error() != nil {
		return tok.Error()
	}

	go func() {
		<-ctx.Done()
		_ = m.Close()
	}()
	return nil
}

func (m *MQTT) PublishState(ev model.StateEvent) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	m.mu.Lock()
	client := m.client
	topic := m.stTopic
	m.mu.Unlock()
	if client == nil || topic == "" {
		return fmt.Errorf("mqtt not started")
	}
	tok := client.Publish(topic, 1, false, string(b))
	tok.Wait()
	return tok.Error()
}

func (m *MQTT) PublishStatus(status string) error {
	b, err := json.Marshal(model.StatusEvent{Status: status, TS: time.Now().Unix()})
	if err != nil {
		return err
	}
	m.mu.Lock()
	client := m.client
	topic := m.sttTopic
	m.mu.Unlock()
	if client == nil || topic == "" {
		return fmt.Errorf("mqtt not started")
	}
	tok := client.Publish(topic, 1, true, string(b))
	tok.Wait()
	return tok.Error()
}

func (m *MQTT) Close() error {
	m.mu.Lock()
	client := m.client
	m.client = nil
	m.mu.Unlock()
	if client != nil && client.IsConnected() {
		client.Disconnect(250)
	}
	return nil
}
