package provider

import (
	"testing"

	"github.com/OJFord/terraform-provider-mullvad/mullvadapi"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestProviderSchema(t *testing.T) {
	if err := Provider().InternalValidate(); err != nil {
		t.Fatal(err)
	}
}

func TestPopulateWireGuardPreservesPublicKeyID(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceMullvadWireguard().Schema, map[string]interface{}{
		"public_key": "public-key",
	})
	d.SetId("public-key")
	err := populateWireGuardResource(d, &mullvadapi.Device{
		ID: "device-id", Name: "device name", PublicKey: "public-key",
		IPv4Address: "10.0.0.1/32", IPv6Address: "fc00::1/128",
		HijackDNS: true, Created: "2025-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}

	if d.Id() != "public-key" || d.Get("device_id") != "device-id" || d.Get("hijack_dns") != true {
		t.Fatalf("unexpected resource state: id=%q device_id=%v hijack_dns=%v", d.Id(), d.Get("device_id"), d.Get("hijack_dns"))
	}
}

func TestPopulateAccountMissingOptionalFields(t *testing.T) {
	d := schema.TestResourceDataRaw(t, accountSchema, nil)
	err := populateAccountResource(d, &mullvadapi.Account{
		ID: "internal-id", Number: "123", Expiry: "2030-01-01T00:00:00Z",
	})
	if err == nil {
		t.Fatal("missing account fields must not be treated as zero values")
	}
}

func TestPopulateAccountDeviceFields(t *testing.T) {
	d := schema.TestResourceDataRaw(t, accountSchema, nil)
	maxDevices, canAdd, hasPayments := 5, true, false
	if err := populateAccountResource(d, &mullvadapi.Account{
		ID: "internal-id", Number: "123", Expiry: "2030-01-01T00:00:00Z",
		MaxDevices: &maxDevices, CanAddDevices: &canAdd, HasPayments: &hasPayments,
	}); err != nil {
		t.Fatal(err)
	}
	if d.Id() != "123" || d.Get("max_devices") != 5 || d.Get("can_add_devices") != true || d.Get("has_payments") != false {
		t.Fatal("account state does not match the API response")
	}
}
