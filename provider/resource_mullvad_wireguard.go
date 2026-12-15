package provider

import (
	"errors"
	"fmt"

	"github.com/OJFord/terraform-provider-mullvad/mullvadapi"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceMullvadWireguard() *schema.Resource {
	return &schema.Resource{
		Description: "Provides a Mullvad WireGuard resource. This can be used to create, read, and delete WireGuard keys on your Mullvad account.",

		Create: resourceMullvadWireguardCreate,
		Read:   resourceMullvadWireguardRead,
		Delete: resourceMullvadWireguardDelete,

		Schema: map[string]*schema.Schema{
			"created": {
				Description: "The date the peer was registered.",
				Computed:    true,
				Type:        schema.TypeString,
			},
			"ipv4_address": {
				Description: "The IPv4 address the registered peer may use (its `AllowedIPs` value to Mullvad's peers).",
				Computed:    true,
				Type:        schema.TypeString,
			},
			"ipv6_address": {
				Description: "The IPv6 address the registered peer may use (its `AllowedIPs` value to Mullvad's peers).",
				Computed:    true,
				Type:        schema.TypeString,
			},
			"public_key": {
				Description: "The public key of the WireGuard peer to register.",
				ForceNew:    true,
				Required:    true,
				Type:        schema.TypeString,
			},
			"device_id": {
				Description: "Mullvad device ID.",
				Computed:    true,
				Type:        schema.TypeString,
			},
			"name": {
				Description: "Mullvad device name.",
				Computed:    true,
				Type:        schema.TypeString,
			},
			"hijack_dns": {
				Description: "Whether Mullvad should redirect DNS traffic for this device.",
				Optional:    true,
				ForceNew:    true,
				Type:        schema.TypeBool,
			},
		},
	}
}

func resourceMullvadWireguardCreate(d *schema.ResourceData, m interface{}) error {
	pubkey := d.Get("public_key").(string)

	device, err := m.(*mullvadapi.Client).AddWireGuardKey(pubkey, d.Get("hijack_dns").(bool))
	if err != nil {
		return err
	}

	d.SetId(pubkey)
	return populateWireGuardResource(d, device)
}

func resourceMullvadWireguardRead(d *schema.ResourceData, m interface{}) error {
	client := m.(*mullvadapi.Client)
	var key *mullvadapi.Device
	var err error
	if id := d.Get("device_id").(string); id != "" {
		key, err = client.GetDevice(id)
	} else {
		key, err = client.GetWireGuardKey(d.Get("public_key").(string))
	}
	if err != nil {
		if errors.Is(err, mullvadapi.ErrKeyNotFound) {
			d.SetId("")
			return nil
		}

		return err
	}

	if key.PublicKey != d.Get("public_key").(string) {
		return fmt.Errorf("Mullvad device %s has a different public key; refusing to discard its state", key.ID)
	}
	return populateWireGuardResource(d, key)
}

func populateWireGuardResource(d *schema.ResourceData, key *mullvadapi.Device) error {
	for name, value := range map[string]interface{}{
		"created":      key.Created,
		"ipv4_address": key.IPv4Address,
		"ipv6_address": key.IPv6Address,
		"device_id":    key.ID,
		"name":         key.Name,
		"hijack_dns":   key.HijackDNS,
	} {
		if err := d.Set(name, value); err != nil {
			return err
		}
	}
	return nil
}

func resourceMullvadWireguardDelete(d *schema.ResourceData, m interface{}) error {
	client := m.(*mullvadapi.Client)
	publicKey := d.Get("public_key").(string)
	if id := d.Get("device_id").(string); id != "" {
		device, err := client.GetDevice(id)
		if errors.Is(err, mullvadapi.ErrKeyNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if device.PublicKey != publicKey {
			return fmt.Errorf("Mullvad device %s has a different public key; refusing to delete it", id)
		}
		return client.RevokeDevice(id)
	}
	return client.RevokeWireGuardKey(publicKey)
}
