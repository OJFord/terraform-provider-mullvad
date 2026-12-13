package provider

import (
	"errors"

	"github.com/OJFord/terraform-provider-mullvad/mullvadapi"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

var accountSchema = map[string]*schema.Schema{
	"account_identifier": {
		Description: "Mullvad's internal account identifier (not the secret account number).",
		Computed:    true,
		Type:        schema.TypeString,
	},
	"can_add_devices": {
		Description: "Whether Mullvad reports that another device can be added.",
		Computed:    true,
		Type:        schema.TypeBool,
	},
	"expires_at": {
		Description: "Timestamp (RFC3339) at which the account expires, without new payment.",
		Computed:    true,
		Type:        schema.TypeString,
	},
	"id": {
		Description: "The (secret) Mullvad account ID.",
		Computed:    true,
		Sensitive:   true,
		Type:        schema.TypeString,
	},
	"has_payments": {
		Description: "Whether Mullvad reports that the account has payments.",
		Computed:    true,
		Type:        schema.TypeBool,
	},
	"max_devices": {
		Description: "Maximum number of devices allowed on the account.",
		Computed:    true,
		Type:        schema.TypeInt,
	},
}

func dataSourceMullvadAccount() *schema.Resource {
	return &schema.Resource{
		Description: "Information about the Mullvad account.",
		Schema:      accountSchema,

		Read: dataSourceMullvadAccountRead,
	}
}

func populateAccountResource(d *schema.ResourceData, acc *mullvadapi.Account) error {
	if acc.MaxDevices == nil || acc.CanAddDevices == nil || acc.HasPayments == nil {
		return errors.New("Mullvad account response is missing device-limit or payment fields")
	}
	d.SetId(acc.Number)
	values := map[string]interface{}{
		"account_identifier": acc.ID,
		"expires_at":         acc.Expiry,
		"max_devices":        *acc.MaxDevices,
		"can_add_devices":    *acc.CanAddDevices,
		"has_payments":       *acc.HasPayments,
	}
	for name, value := range values {
		if err := d.Set(name, value); err != nil {
			return err
		}
	}
	return nil
}

func dataSourceMullvadAccountRead(d *schema.ResourceData, m interface{}) error {
	acc, err := m.(*mullvadapi.Client).GetAccount()
	if err != nil {
		return err
	}

	return populateAccountResource(d, acc)
}
