package mullvadapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
)

type Client struct {
	http          *resty.Client
	mu            sync.Mutex
	accountNumber string
	token         string
	expiry        time.Time
}

func GetClient(accountNumber string) (*Client, error) {
	return &Client{
		http:          resty.New().SetBaseURL("https://api.mullvad.net").SetTimeout(30 * time.Second),
		accountNumber: accountNumber,
	}, nil
}

type apiError struct {
	Status int
	Code   string
}

func (e *apiError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("Mullvad API returned HTTP %d (%s)", e.Status, e.Code)
	}
	return fmt.Sprintf("Mullvad API returned HTTP %d", e.Status)
}

func responseError(resp *resty.Response) error {
	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(resp.Body(), &body)
	return &apiError{Status: resp.StatusCode(), Code: body.Code}
}

// SetAccount selects the account for this client, refusing to silently switch accounts.
func (c *Client) SetAccount(number string) error {
	if number == "" {
		return errors.New("Mullvad account number is required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accountNumber != "" && c.accountNumber != number {
		return errors.New("this provider is already configured for a different Mullvad account")
	}
	c.accountNumber = number
	return nil
}

func (c *Client) AccountNumber() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.accountNumber
}

func (c *Client) accessToken(invalidate string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accountNumber == "" {
		return "", errors.New("Mullvad account number is required; configure account_id or create/import an account first")
	}
	if invalidate != "" && c.token == invalidate {
		c.token = ""
	}
	if c.token != "" && time.Now().Add(30*time.Second).Before(c.expiry) {
		return c.token, nil
	}
	var result struct {
		AccessToken string    `json:"access_token"`
		Expiry      time.Time `json:"expiry"`
	}
	resp, err := c.http.R().SetBody(map[string]string{"account_number": c.accountNumber}).SetResult(&result).Post("/auth/v1/token")
	if err != nil {
		return "", fmt.Errorf("request Mullvad access token: %w", err)
	}
	if resp.StatusCode() != http.StatusOK {
		return "", responseError(resp)
	}
	if result.AccessToken == "" || !result.Expiry.After(time.Now()) {
		return "", errors.New("Mullvad API returned an invalid or expired access token")
	}
	c.token, c.expiry = result.AccessToken, result.Expiry
	return c.token, nil
}

func (c *Client) request(method, path string, body, result interface{}, authenticated bool, expected ...int) (*resty.Response, error) {
	var token string
	var err error
	if authenticated {
		token, err = c.accessToken("")
		if err != nil {
			return nil, err
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		req := c.http.R()
		if body != nil {
			req.SetBody(body)
		}
		if result != nil {
			req.SetResult(result)
		}
		if authenticated {
			req.SetAuthToken(token)
		}
		resp, err := req.Execute(method, path)
		if err != nil {
			return nil, fmt.Errorf("Mullvad API %s %s: %w", method, path, err)
		}
		if authenticated && resp.StatusCode() == http.StatusUnauthorized && attempt == 0 {
			token, err = c.accessToken(token)
			if err != nil {
				return nil, err
			}
			continue
		}
		for _, status := range expected {
			if resp.StatusCode() == status {
				return resp, nil
			}
		}
		return resp, responseError(resp)
	}
	return nil, errors.New("Mullvad authentication failed after refresh")
}
