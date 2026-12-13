package mullvadapi

import (
	"errors"
	"net/http"
	"sort"
)

func (c *Client) ListCities() (*[]CityResponse, error) {
	var response struct {
		Locations map[string]struct {
			City string `json:"city"`
		} `json:"locations"`
	}
	_, err := c.request(http.MethodGet, "/app/v1/relays", nil, &response, false, http.StatusOK)
	if err != nil {
		return nil, err
	}
	if response.Locations == nil {
		return nil, errors.New("Mullvad returned an invalid locations list")
	}
	cities := make([]CityResponse, 0, len(response.Locations))
	for code, location := range response.Locations {
		cities = append(cities, CityResponse{CountryCityCode: code, Name: location.City})
	}
	sort.Slice(cities, func(i, j int) bool { return cities[i].CountryCityCode < cities[j].CountryCityCode })
	return &cities, nil
}
