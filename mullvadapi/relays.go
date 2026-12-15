package mullvadapi

import (
	"errors"
	"net/http"
)

func (c *Client) ListRelays(kind string) (*[]RelayResponse, error) {
	var all []RelayResponse
	_, err := c.request(http.MethodGet, "/www/relays/all", nil, &all, false, http.StatusOK)
	if err != nil {
		return nil, err
	}
	if all == nil {
		return nil, errors.New("Mullvad returned an invalid relay list")
	}
	if kind == "" || kind == "all" {
		return &all, nil
	}
	filtered := make([]RelayResponse, 0)
	for _, relay := range all {
		if relay.Type == kind {
			filtered = append(filtered, relay)
		}
	}
	return &filtered, nil
}
