// Package weather fetches the KMA short-term forecast, aggregates it per
// day, and resolves the weather of any day by interpolating gaps.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TechieQuokka/plant/internal/day"
)

const (
	baseURL   = "https://apis.data.go.kr/1360000/VilageFcstInfoService_2.0"
	pageRows  = 1000
	maxPages  = 5
	bodyLimit = 5 << 20
)

// Client calls the KMA short-term forecast API on data.go.kr.
type Client struct {
	HTTP       *http.Client
	ServiceKey string
	BaseURL    string // optional override (tests)
}

// Hourly is one forecast time slot.
type Hourly struct {
	Date string // YYYYMMDD (KST)
	Temp float64
	RH   float64
	Sky  int // 1 clear, 3 mostly cloudy, 4 overcast
	has  int // bit flags of received categories
}

const (
	hasTemp = 1 << iota
	hasRH
	hasSky
)

type apiResponse struct {
	Response struct {
		Header struct {
			ResultCode string `json:"resultCode"`
			ResultMsg  string `json:"resultMsg"`
		} `json:"header"`
		Body struct {
			TotalCount int `json:"totalCount"`
			Items      struct {
				Item []struct {
					Category  string `json:"category"`
					FcstDate  string `json:"fcstDate"`
					FcstTime  string `json:"fcstTime"`
					FcstValue string `json:"fcstValue"`
				} `json:"item"`
			} `json:"items"`
		} `json:"body"`
	} `json:"response"`
}

// BaseTime returns the latest available short-term forecast issue time.
// Forecasts are issued at 02, 05, 08, 11, 14, 17, 20, 23 KST and become
// available about 10 minutes later.
func BaseTime(now time.Time) (date, hhmm string) {
	t := now.In(day.KST).Add(-10 * time.Minute)
	h := t.Hour()
	if h < 2 {
		prev := t.AddDate(0, 0, -1)
		return prev.Format("20060102"), "2300"
	}
	return t.Format("20060102"), fmt.Sprintf("%02d00", h-(h-2)%3)
}

// Forecast fetches the short-term forecast for grid (nx, ny) and returns
// the hourly slots that have temperature, humidity and sky values.
func (c *Client) Forecast(ctx context.Context, nx, ny int, now time.Time) ([]Hourly, error) {
	bd, bt := BaseTime(now)
	slots := map[string]*Hourly{}
	var order []string

	for page := 1; page <= maxPages; page++ {
		r, err := c.call(ctx, url.Values{
			"pageNo":    {strconv.Itoa(page)},
			"numOfRows": {strconv.Itoa(pageRows)},
			"base_date": {bd},
			"base_time": {bt},
			"nx":        {strconv.Itoa(nx)},
			"ny":        {strconv.Itoa(ny)},
		})
		if err != nil {
			return nil, err
		}
		items := r.Response.Body.Items.Item
		for _, it := range items {
			key := it.FcstDate + it.FcstTime
			s := slots[key]
			if s == nil {
				s = &Hourly{Date: it.FcstDate}
				slots[key] = s
				order = append(order, key)
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(it.FcstValue), 64)
			if err != nil {
				continue
			}
			switch it.Category {
			case "TMP":
				s.Temp, s.has = v, s.has|hasTemp
			case "REH":
				s.RH, s.has = v, s.has|hasRH
			case "SKY":
				s.Sky, s.has = int(v), s.has|hasSky
			}
		}
		if page*pageRows >= r.Response.Body.TotalCount || len(items) == 0 {
			break
		}
	}

	out := make([]Hourly, 0, len(order))
	for _, k := range order {
		if s := slots[k]; s.has == hasTemp|hasRH|hasSky {
			out = append(out, *s)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("forecast contained no usable time slots")
	}
	return out, nil
}

func (c *Client) call(ctx context.Context, params url.Values) (*apiResponse, error) {
	q := url.Values{}
	q.Set("serviceKey", c.ServiceKey) // decoded key; Encode() escapes it once
	q.Set("dataType", "JSON")
	for k, v := range params {
		q[k] = v
	}
	base := c.BaseURL
	if base == "" {
		base = baseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/getVilageFcst?"+q.Encode(), nil)
	if err != nil {
		return nil, errors.New("build forecast request")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		// *url.Error embeds the full URL, which contains the service key.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("weather request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, bodyLimit))
	if err != nil {
		return nil, fmt.Errorf("read weather response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather API HTTP %d", resp.StatusCode)
	}
	var r apiResponse
	if err := json.Unmarshal(body, &r); err != nil {
		// Gateway errors (e.g. an invalid key) come back as XML or text.
		return nil, errors.New("weather API returned a non-JSON response (check the service key)")
	}
	if code := r.Response.Header.ResultCode; code != "00" {
		return nil, fmt.Errorf("weather API error %s: %s", code, r.Response.Header.ResultMsg)
	}
	return &r, nil
}
