package provider

import (
	"github.com/OJFord/terraform-provider-mullvad/mullvadapi"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceMullvadAccount() *schema.Resource {
	return &schema.Resource{
		Description: "Creates or imports a Mullvad account. Destroying this resource removes it from Terraform state but does not delete the account.",
		Schema:      accountSchema,

		Importer: &schema.ResourceImporter{
			State: importAccount,
		},

		Create: resourceMullvadAccountCreate,
		Read:   resourceMullvadAccountRead,
		Delete: resourceMullvadAccountDelete,
	}
}

func importAccount(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	return []*schema.ResourceData{d}, nil
}

func resourceMullvadAccountCreate(d *schema.ResourceData, m interface{}) error {
	acc, err := m.(*mullvadapi.Client).CreateAccount()
	if err != nil {
		return err
	}

	d.SetId(acc.Number)
	return resourceMullvadAccountRead(d, m)
}

func resourceMullvadAccountRead(d *schema.ResourceData, m interface{}) error {
	client := m.(*mullvadapi.Client)
	if err := client.SetAccount(d.Id()); err != nil {
		return err
	}
	acc, err := client.GetAccount()
	if err != nil {
		return err
	}

	return populateAccountResource(d, acc)
}

func resourceMullvadAccountDelete(d *schema.ResourceData, m interface{}) error {
	// I don't think there's a way to delete, so just NOP & forget.
	return nil
}
