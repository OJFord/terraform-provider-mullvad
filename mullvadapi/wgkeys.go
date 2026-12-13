package mullvadapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

var ErrKeyNotFound = errors.New("Mullvad device not found")

func (c *Client) AddWireGuardKey(publicKey string, hijackDNS bool) (*Device, error) {
	var device Device
	_, err := c.request(http.MethodPost, "/accounts/v1/devices", map[string]interface{}{
		"pubkey": publicKey, "hijack_dns": hijackDNS,
	}, &device, true, http.StatusCreated)
	if err != nil {
		return nil, err
	}
	if device.ID == "" || device.PublicKey != publicKey {
		return nil, errors.New("Mullvad returned an invalid created device")
	}
	return &device, nil
}

func (c *Client) ListWireGuardKeys() ([]Device, error) {
	var devices []Device
	_, err := c.request(http.MethodGet, "/accounts/v1/devices", nil, &devices, true, http.StatusOK)
	if err != nil {
		return nil, err
	}
	if devices == nil {
		return nil, errors.New("Mullvad returned an invalid device list")
	}
	for _, device := range devices {
		if device.ID == "" || device.PublicKey == "" {
			return nil, errors.New("Mullvad returned a device without an ID or public key")
		}
	}
	return devices, nil
}

func (c *Client) GetWireGuardKey(publicKey string) (*Device, error) {
	devices, err := c.ListWireGuardKeys()
	if err != nil {
		return nil, err
	}
	for _, device := range devices {
		if device.PublicKey == publicKey {
			return &device, nil
		}
	}
	return nil, ErrKeyNotFound
}

func (c *Client) GetDevice(id string) (*Device, error) {
	var device Device
	_, err := c.request(http.MethodGet, "/accounts/v1/devices/"+url.PathEscape(id), nil, &device, true, http.StatusOK)
	if e := new(apiError); errors.As(err, &e) && e.Status == http.StatusNotFound {
		return nil, ErrKeyNotFound
	}
	if err != nil {
		return nil, err
	}
	if device.ID != id || device.PublicKey == "" {
		return nil, fmt.Errorf("Mullvad returned an invalid response for device %s", id)
	}
	return &device, nil
}

func (c *Client) RevokeWireGuardKey(publicKey string) error {
	device, err := c.GetWireGuardKey(publicKey)
	if errors.Is(err, ErrKeyNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return c.RevokeDevice(device.ID)
}

func (c *Client) RevokeDevice(id string) error {
	_, err := c.request(http.MethodDelete, "/accounts/v1/devices/"+url.PathEscape(id), nil, nil, true, http.StatusNoContent)
	if e := new(apiError); errors.As(err, &e) && e.Status == http.StatusNotFound {
		return nil
	}
	return err
}
