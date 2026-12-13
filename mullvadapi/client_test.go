package mullvadapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc, account string) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := GetClient(account)
	if err != nil {
		t.Fatal(err)
	}
	client.http.SetBaseURL(server.URL)
	return client
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, value interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Error(err)
	}
}

func TestAccountCreationAndRead(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/accounts/v1/accounts":
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "" {
				t.Errorf("unexpected account creation request: %s %s", r.Method, r.Header.Get("Authorization"))
			}
			writeJSON(t, w, http.StatusCreated, map[string]string{"number": "123456"})
		case "/auth/v1/token":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["account_number"] != "123456" {
				t.Errorf("unexpected token request: %v, %v", body, err)
			}
			writeJSON(t, w, http.StatusOK, map[string]string{"access_token": "secret", "expiry": time.Now().Add(time.Hour).Format(time.RFC3339)})
		case "/accounts/v1/accounts/me":
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Errorf("missing bearer token")
			}
			writeJSON(t, w, http.StatusOK, map[string]string{"id": "uuid", "expiry": "2030-01-02T03:04:05Z"})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, "")
	created, err := client.CreateAccount()
	if err != nil || created.Number != "123456" {
		t.Fatalf("create: %+v, %v", created, err)
	}
	account, err := client.GetAccount()
	if err != nil || *account != (Account{ID: "uuid", Number: "123456", Expiry: "2030-01-02T03:04:05Z"}) {
		t.Fatalf("account: %+v, %v", account, err)
	}
	if _, err := client.CreateAccount(); err == nil {
		t.Fatal("creating a second account should fail before sending a request")
	}
	if err := client.SetAccount("different"); err == nil {
		t.Fatal("switching accounts must fail")
	}
}

func TestTokenRefreshAndConcurrentRequests(t *testing.T) {
	var tokens atomic.Int32
	var reject atomic.Bool
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/v1/token":
			n := tokens.Add(1)
			writeJSON(t, w, http.StatusOK, map[string]string{"access_token": fmt.Sprintf("token-%d", n), "expiry": time.Now().Add(time.Hour).Format(time.RFC3339)})
		case "/accounts/v1/accounts/me":
			if reject.Swap(false) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Authorization") == "" {
				t.Error("missing authorization")
			}
			writeJSON(t, w, http.StatusOK, map[string]string{"id": "id", "expiry": "2030-01-01T00:00:00Z"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}, "123")

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.GetAccount(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if tokens.Load() != 1 {
		t.Fatalf("expected one shared token, got %d", tokens.Load())
	}
	reject.Store(true)
	if _, err := client.GetAccount(); err != nil {
		t.Fatal(err)
	}
	if tokens.Load() != 2 {
		t.Fatalf("401 should refresh once, got %d tokens", tokens.Load())
	}
	client.mu.Lock()
	client.expiry = time.Now().Add(-time.Second)
	client.mu.Unlock()
	if _, err := client.GetAccount(); err != nil {
		t.Fatal(err)
	}
	if tokens.Load() != 3 {
		t.Fatalf("expired token should refresh, got %d tokens", tokens.Load())
	}
}

func TestAuthenticationFailures(t *testing.T) {
	t.Run("missing account", func(t *testing.T) {
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			t.Error("unexpected request without account")
		}, "")
		if _, err := client.GetAccount(); err == nil {
			t.Fatal("expected missing account error")
		}
	})
	t.Run("invalid token response", func(t *testing.T) {
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(t, w, http.StatusOK, map[string]string{"access_token": "token", "expiry": "2000-01-01T00:00:00Z"})
		}, "123")
		if _, err := client.GetAccount(); err == nil {
			t.Fatal("expected expired token error")
		}
	})
	t.Run("unauthorized retries once", func(t *testing.T) {
		var requests int
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/auth/v1/token" {
				writeJSON(t, w, http.StatusOK, map[string]string{"access_token": "token", "expiry": time.Now().Add(time.Hour).Format(time.RFC3339)})
				return
			}
			requests++
			writeJSON(t, w, http.StatusUnauthorized, map[string]string{"code": "INVALID_ACCESS_TOKEN"})
		}, "123")
		_, err := client.GetAccount()
		if err == nil || requests != 2 {
			t.Fatalf("expected failure after two attempts: %v, %d", err, requests)
		}
	})
}

func TestDeviceLifecycleAndLegacyKeyLookup(t *testing.T) {
	var deleted bool
	device := Device{ID: "device-id", Name: "name", PublicKey: "public-key", IPv4Address: "10.0.0.1/32", IPv6Address: "fc00::1/128", HijackDNS: true, Created: "2025-01-01T00:00:00Z"}
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/v1/token" {
			writeJSON(t, w, http.StatusOK, map[string]string{"access_token": "token", "expiry": time.Now().Add(time.Hour).Format(time.RFC3339)})
			return
		}
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing bearer token")
		}
		switch {
		case r.URL.Path == "/accounts/v1/devices" && r.Method == http.MethodPost:
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !reflect.DeepEqual(body, map[string]interface{}{"pubkey": "public-key", "hijack_dns": true}) {
				t.Errorf("unexpected device request: %v, %v", body, err)
			}
			writeJSON(t, w, http.StatusCreated, device)
		case r.URL.Path == "/accounts/v1/devices" && r.Method == http.MethodGet:
			if deleted {
				writeJSON(t, w, http.StatusOK, []Device{})
			} else {
				writeJSON(t, w, http.StatusOK, []Device{device})
			}
		case r.URL.Path == "/accounts/v1/devices/device-id" && r.Method == http.MethodGet:
			if deleted {
				w.WriteHeader(http.StatusNotFound)
			} else {
				writeJSON(t, w, http.StatusOK, device)
			}
		case r.URL.Path == "/accounts/v1/devices/device-id" && r.Method == http.MethodDelete:
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, "123")
	got, err := client.AddWireGuardKey(device.PublicKey, true)
	if err != nil || *got != device {
		t.Fatalf("create: %+v, %v", got, err)
	}
	got, err = client.GetWireGuardKey(device.PublicKey)
	if err != nil || *got != device {
		t.Fatalf("legacy lookup: %+v, %v", got, err)
	}
	got, err = client.GetDevice(device.ID)
	if err != nil || *got != device {
		t.Fatalf("get device: %+v, %v", got, err)
	}
	if err := client.RevokeWireGuardKey(device.PublicKey); err != nil {
		t.Fatal(err)
	}
	if err := client.RevokeWireGuardKey(device.PublicKey); err != nil {
		t.Fatalf("deleting absent key should succeed: %v", err)
	}
	if _, err := client.GetDevice(device.ID); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("expected device not found, got %v", err)
	}
}

func TestPublicRelayAndCityEndpoints(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("public endpoints should not receive authorization")
		}

		switch r.URL.Path {
		case "/app/v1/relays":
			writeJSON(t, w, http.StatusOK, map[string]interface{}{"locations": map[string]interface{}{
				"se-sto": map[string]string{"city": "Stockholm"},
				"gb-lon": map[string]string{"city": "London"},
			}})
		case "/www/relays/all":
			writeJSON(t, w, http.StatusOK, []map[string]interface{}{
				{"hostname": "gb-lon-wg-001", "fqdn": "gb-lon-wg-001.relays.mullvad.net", "type": "wireguard", "ipv6_addr_in": nil},
				{"hostname": "gb-lon-br-001", "type": "bridge"},
			})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, "")
	cities, err := client.ListCities()
	if err != nil || !reflect.DeepEqual(*cities, []CityResponse{{"gb-lon", "London"}, {"se-sto", "Stockholm"}}) {
		t.Fatalf("cities: %+v, %v", cities, err)
	}
	relays, err := client.ListRelays("wireguard")
	if err != nil || len(*relays) != 1 || (*relays)[0].FQDN != "gb-lon-wg-001.relays.mullvad.net" {
		t.Fatalf("relays: %+v, %v", relays, err)
	}
	all, err := client.ListRelays("")
	if err != nil || len(*all) != 2 {
		t.Fatalf("all relays: %+v, %v", all, err)
	}
}

func TestMalformedDeviceListDoesNotLookLikeMissingKey(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/v1/token" {
			writeJSON(t, w, http.StatusOK, map[string]string{"access_token": "token", "expiry": time.Now().Add(time.Hour).Format(time.RFC3339)})
			return
		}

		writeJSON(t, w, http.StatusOK, []map[string]string{{"id": "device-id"}})
	}, "123")
	_, err := client.GetWireGuardKey("public-key")
	if err == nil || errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("malformed list must not be treated as a missing device: %v", err)
	}
}

func TestAccountAdditionalFields(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/v1/token" {
			writeJSON(t, w, http.StatusOK, map[string]string{"access_token": "token", "expiry": time.Now().Add(time.Hour).Format(time.RFC3339)})
			return
		}
		writeJSON(t, w, http.StatusOK, map[string]interface{}{
			"id": "account", "expiry": "2030-01-01T00:00:00Z",
			"max_devices": 5, "can_add_devices": true, "has_payments": false,
		})
	}, "123")
	account, err := client.GetAccount()
	if err != nil {
		t.Fatal(err)
	}
	if account.MaxDevices == nil || *account.MaxDevices != 5 ||
		account.CanAddDevices == nil || !*account.CanAddDevices ||
		account.HasPayments == nil || *account.HasPayments {
		t.Fatalf("account fields were not decoded correctly: %+v", account)
	}
}
