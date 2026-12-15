package mullvadapi

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

func (c *Client) CreateAccount() (*Account, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accountNumber != "" {
		return nil, errors.New("cannot create an account when this provider already has an account")
	}
	var result struct {
		Number string `json:"number"`
	}
	_, err := c.request(http.MethodPost, "/accounts/v1/accounts", nil, &result, false, http.StatusCreated)
	if err != nil {
		return nil, err
	}
	if result.Number == "" {
		return nil, errors.New("Mullvad account creation returned no account number")
	}
	c.accountNumber = result.Number
	return &Account{Number: result.Number}, nil
}

func (c *Client) GetAccount() (*Account, error) {
	var response struct {
		ID            string `json:"id"`
		Expiry        string `json:"expiry"`
		MaxDevices    *int   `json:"max_devices"`
		CanAddDevices *bool  `json:"can_add_devices"`
		HasPayments   *bool  `json:"has_payments"`
	}
	_, err := c.request(http.MethodGet, "/accounts/v1/accounts/me", nil, &response, true, http.StatusOK)
	if err != nil {
		return nil, err
	}
	if response.ID == "" {
		return nil, errors.New("Mullvad returned an account without an ID")
	}
	if _, err := time.Parse(time.RFC3339, response.Expiry); err != nil {
		return nil, fmt.Errorf("Mullvad returned an invalid account expiry: %w", err)
	}
	if response.MaxDevices != nil && *response.MaxDevices < 0 {
		return nil, errors.New("Mullvad returned an invalid device limit")
	}
	return &Account{
		ID: response.ID, Number: c.AccountNumber(), Expiry: response.Expiry,
		MaxDevices: response.MaxDevices, CanAddDevices: response.CanAddDevices, HasPayments: response.HasPayments,
	}, nil
}
