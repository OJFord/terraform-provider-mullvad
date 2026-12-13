package provider

import (
	"strings"

	"github.com/OJFord/terraform-provider-mullvad/mullvadapi"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"account_id": {
				Description: "Secret account number used to authenticate with the API. Required for account and device operations unless a `mullvad_account` resource creates or imports an account. Public relay and city data do not require an account. Use a separate provider configuration for each account.",
				Optional:    true,
				Sensitive:   true,
				Type:        schema.TypeString,
			},
		},
		DataSourcesMap: map[string]*schema.Resource{
			"mullvad_account": dataSourceMullvadAccount(),
			"mullvad_city":    dataSourceMullvadCity(),
			"mullvad_relay":   dataSourceMullvadRelay(),
		},
		ResourcesMap: map[string]*schema.Resource{
			"mullvad_account":   resourceMullvadAccount(),
			"mullvad_wireguard": resourceMullvadWireguard(),
		},
		ConfigureFunc: providerConfigure,
	}
}

func providerConfigure(d *schema.ResourceData) (interface{}, error) {
	return mullvadapi.GetClient(strings.Replace(d.Get("account_id").(string), " ", "", -1))
}
