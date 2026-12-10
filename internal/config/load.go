package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/local/remote-launcher/internal/model"
)

// DefaultListenAddr 是局域网直连模式的默认监听地址。
const DefaultListenAddr = "0.0.0.0:17890"

func Path() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "RemoteLauncher")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func Load() (*model.Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		c := Example()
		if err := Save(c); err != nil {
			return nil, err
		}
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	var c model.Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	changed := c.ListenAddr == "" || c.DeviceID == ""
	applyDefaults(&c)
	if changed {
		_ = Save(&c)
	}
	return &c, nil
}

func Save(c *model.Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func applyDefaults(c *model.Config) {
	if c.DeviceID == "" {
		c.DeviceID = "device-" + strconvTimestamp()
	}
	if c.ListenAddr == "" {
		c.ListenAddr = DefaultListenAddr
	}
	for i := range c.Entries {
		if c.Entries[i].Kind == "" {
			c.Entries[i].Kind = model.KindEXE
		}
		if c.Entries[i].ClosePolicy == "" {
			c.Entries[i].ClosePolicy = model.CloseOwned
		}
		if c.Entries[i].ID == "" {
			c.Entries[i].ID = "tool_" + strconvTimestamp()
		}
		if c.Entries[i].Icon == "" {
			c.Entries[i].Icon = "桌面11.svg"
		}
	}
}

func strconvTimestamp() string {
	return time.Now().Format("20060102150405")
}

func Example() *model.Config {
	c := &model.Config{
		DeviceID:   "device-" + strconvTimestamp(),
		ListenAddr: DefaultListenAddr,
		Broker:     "",
		Secret:     "",
		Entries:    []model.Entry{},
	}
	applyDefaults(c)
	return c
}
