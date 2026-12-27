package prayer

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Coordinate represents latitude & longitude
type Coordinate struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Built-in coordinates for major Indonesian cities (zero-network, instant, no-timeout)
var KnownCoordinates = map[string]Coordinate{
	"bogor":             {Latitude: -6.595, Longitude: 106.816},
	"kabupaten bogor":   {Latitude: -6.48, Longitude: 106.82},
	"kab. bogor":        {Latitude: -6.48, Longitude: 106.82},
	"kota bogor":        {Latitude: -6.595, Longitude: 106.816},
	"jakarta":           {Latitude: -6.2088, Longitude: 106.8456},
	"jakarta pusat":     {Latitude: -6.1805, Longitude: 106.8284},
	"jakarta selatan":   {Latitude: -6.2615, Longitude: 106.8106},
	"jakarta barat":     {Latitude: -6.1683, Longitude: 106.7588},
	"jakarta timur":     {Latitude: -6.2250, Longitude: 106.9004},
	"jakarta utara":     {Latitude: -6.1384, Longitude: 106.8640},
	"depok":             {Latitude: -6.4025, Longitude: 106.7942},
	"tangerang":         {Latitude: -6.1783, Longitude: 106.6319},
	"tangerang selatan": {Latitude: -6.2888, Longitude: 106.7179},
	"tangsel":           {Latitude: -6.2888, Longitude: 106.7179},
	"bekasi":            {Latitude: -6.2383, Longitude: 106.9756},
	"bandung":           {Latitude: -6.9175, Longitude: 107.6191},
	"semarang":          {Latitude: -6.9667, Longitude: 110.4167},
	"surabaya":          {Latitude: -7.2575, Longitude: 112.7521},
	"yogyakarta":        {Latitude: -7.7956, Longitude: 110.3695},
	"jogja":             {Latitude: -7.7956, Longitude: 110.3695},
	"solo":              {Latitude: -7.5755, Longitude: 110.8243},
	"surakarta":         {Latitude: -7.5755, Longitude: 110.8243},
	"malang":            {Latitude: -7.9666, Longitude: 112.6326},
	"cirebon":           {Latitude: -6.7320, Longitude: 108.5523},
	"serang":            {Latitude: -6.1104, Longitude: 106.1640},
	"sukabumi":          {Latitude: -6.9277, Longitude: 106.9300},
	"tasikmalaya":       {Latitude: -7.3274, Longitude: 108.2207},
	"medan":             {Latitude: 3.5952, Longitude: 98.6722},
	"palembang":         {Latitude: -2.9761, Longitude: 104.7754},
	"padang":            {Latitude: -0.9471, Longitude: 100.4172},
	"pekanbaru":         {Latitude: 0.5071, Longitude: 101.4478},
	"lampung":           {Latitude: -5.4500, Longitude: 105.2667},
	"bandar lampung":    {Latitude: -5.4500, Longitude: 105.2667},
	"denpasar":          {Latitude: -8.6705, Longitude: 115.2126},
	"bali":              {Latitude: -8.6705, Longitude: 115.2126},
	"makassar":          {Latitude: -5.1477, Longitude: 119.4327},
	"banjarmasin":       {Latitude: -3.3167, Longitude: 114.5901},
	"samarinda":         {Latitude: -0.5022, Longitude: 117.1536},
	"balikpapan":        {Latitude: -1.2654, Longitude: 116.8312},
	"pontianak":         {Latitude: -0.0263, Longitude: 109.3425},
	"manado":            {Latitude: 1.4748, Longitude: 124.8421},
	"mataram":           {Latitude: -8.5833, Longitude: 116.1167},
	"lombok":            {Latitude: -8.5833, Longitude: 116.1167},
	"aceh":              {Latitude: 5.5483, Longitude: 95.3238},
	"banda aceh":        {Latitude: 5.5483, Longitude: 95.3238},
}

// TimeAdjustments meniru PRAYER_TIME_ADJUSTMENTS (menit) dari config/api.js legacy.
var TimeAdjustments = map[string]int{
	"Fajr":    2,
	"Sunrise": -3,
	"Dhuhr":   3,
	"Asr":     0,
	"Maghrib": 2,
	"Isha":    1,
}

const (
	aladhanMethod         = 99
	aladhanMethodSettings = "20,null,18"
)

// adjustTime menggeser "HH:MM" sebanyak minutes (bisa negatif).
func adjustTime(value string, minutes int) string {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) < 2 {
		return value
	}
	var h, m int
	fmt.Sscanf(parts[0], "%d", &h)
	fmt.Sscanf(parts[1], "%d", &m)

	total := h*60 + m + minutes
	for total < 0 {
		total += 24 * 60
	}
	total %= 24 * 60

	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

// Schedule holds daily prayer timings
type Schedule struct {
	City      string `json:"city"`
	Date      string `json:"date"`
	HijriDate string `json:"hijriDate"`
	Fajr      string `json:"Fajr"`
	Sunrise   string `json:"Sunrise"`
	Dhuhr     string `json:"Dhuhr"`
	Asr       string `json:"Asr"`
	Maghrib   string `json:"Maghrib"`
	Isha      string `json:"Isha"`
}

// GetSchedule fetches prayer times using Aladhan API, with MyQuran as fallback
func GetSchedule(city string) (*Schedule, error) {
	norm := strings.ToLower(strings.TrimSpace(city))
	if norm == "" {
		norm = "bogor"
	}

	coords, ok := KnownCoordinates[norm]
	if !ok {
		// Parity: legacy getCityCoordinates() mencoba Aladhan lalu Nominatim.
		coords, ok = lookupCoordinates(city)
	}
	now := time.Now()
	dateStr := now.Format("02-01-2006")

	client := &http.Client{Timeout: 7 * time.Second}

	if ok {
		apiURL := fmt.Sprintf("https://api.aladhan.com/v1/timings/%s?latitude=%f&longitude=%f&method=%d&methodSettings=%s",
			dateStr, coords.Latitude, coords.Longitude, aladhanMethod, aladhanMethodSettings)
		resp, err := client.Get(apiURL)
		if err == nil && resp.StatusCode == http.StatusOK {
			defer resp.Body.Close()
			var res struct {
				Data struct {
					Timings map[string]string `json:"timings"`
					Date    struct {
						Hijri struct {
							Day   string `json:"day"`
							Month struct {
								En string `json:"en"`
								Ar string `json:"ar"`
							} `json:"month"`
							Year string `json:"year"`
						} `json:"hijri"`
					} `json:"date"`
				} `json:"data"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&res); err == nil && len(res.Data.Timings) > 0 {
				t := res.Data.Timings
				h := res.Data.Date.Hijri
				monthName := h.Month.En
				if monthName == "" {
					monthName = h.Month.Ar
				}
				if monthName == "" {
					monthName = "Bulan"
				}
				hijriText := fmt.Sprintf("%s %s %s H", h.Day, monthName, h.Year)

				return &Schedule{
					City:      city,
					Date:      now.Format("02 January 2006"),
					HijriDate: hijriText,
					Fajr:      adjustTime(cleanTime(t["Fajr"]), TimeAdjustments["Fajr"]),
					Sunrise:   adjustTime(cleanTime(t["Sunrise"]), TimeAdjustments["Sunrise"]),
					Dhuhr:     adjustTime(cleanTime(t["Dhuhr"]), TimeAdjustments["Dhuhr"]),
					Asr:       adjustTime(cleanTime(t["Asr"]), TimeAdjustments["Asr"]),
					Maghrib:   adjustTime(cleanTime(t["Maghrib"]), TimeAdjustments["Maghrib"]),
					Isha:      adjustTime(cleanTime(t["Isha"]), TimeAdjustments["Isha"]),
				}, nil
			}
		}
	}

	// Fallback to MyQuran API (Kemenag RI)
	return getScheduleFromMyQuran(city)
}

// lookupCoordinates mencari koordinat kota yang tidak ada di daftar lokal.
func lookupCoordinates(city string) (Coordinate, bool) {
	if strings.TrimSpace(city) == "" {
		return Coordinate{}, false
	}

	client := &http.Client{Timeout: 5 * time.Second}

	aladhanURL := fmt.Sprintf("https://api.aladhan.com/v1/timingsByCity?city=%s&country=Indonesia&method=20", url.QueryEscape(city))
	if resp, err := client.Get(aladhanURL); err == nil {
		defer resp.Body.Close()
		var out struct {
			Data struct {
				Meta struct {
					Latitude  float64 `json:"latitude"`
					Longitude float64 `json:"longitude"`
				} `json:"meta"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err == nil && out.Data.Meta.Latitude != 0 {
			return Coordinate{Latitude: out.Data.Meta.Latitude, Longitude: out.Data.Meta.Longitude}, true
		}
	}

	nominatimURL := fmt.Sprintf("https://nominatim.openstreetmap.org/search?q=%s,%%20Indonesia&format=json&limit=1", url.QueryEscape(city))
	req, err := http.NewRequest(http.MethodGet, nominatimURL, nil)
	if err != nil {
		return Coordinate{}, false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; wa-bot/1.0)")

	nResp, err := client.Do(req)
	if err != nil {
		return Coordinate{}, false
	}
	defer nResp.Body.Close()

	var results []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}
	if err := json.NewDecoder(nResp.Body).Decode(&results); err != nil || len(results) == 0 {
		return Coordinate{}, false
	}

	var lat, lon float64
	fmt.Sscanf(results[0].Lat, "%f", &lat)
	fmt.Sscanf(results[0].Lon, "%f", &lon)
	if lat == 0 {
		return Coordinate{}, false
	}
	return Coordinate{Latitude: lat, Longitude: lon}, true
}

func getScheduleFromMyQuran(city string) (*Schedule, error) {
	client := &http.Client{Timeout: 6 * time.Second}
	searchURL := fmt.Sprintf("https://api.myquran.com/v2/sholat/kota/cari/%s", url.QueryEscape(city))

	resp, err := client.Get(searchURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var searchRes struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&searchRes); err != nil || len(searchRes.Data) == 0 {
		return nil, fmt.Errorf("kota tidak ditemukan di MyQuran")
	}

	cityID := searchRes.Data[0].ID
	now := time.Now()
	schedURL := fmt.Sprintf("https://api.myquran.com/v2/sholat/jadwal/%s/%s", cityID, now.Format("2006/01/02"))

	schedResp, err := client.Get(schedURL)
	if err != nil {
		return nil, err
	}
	defer schedResp.Body.Close()

	var schedData struct {
		Data struct {
			Jadwal struct {
				Subuh   string `json:"subuh"`
				Terbit  string `json:"terbit"`
				Dzuhur  string `json:"dzuhur"`
				Ashar   string `json:"ashar"`
				Maghrib string `json:"maghrib"`
				Isya    string `json:"isya"`
				Tanggal string `json:"tanggal"`
			} `json:"jadwal"`
		} `json:"data"`
	}

	if err := json.NewDecoder(schedResp.Body).Decode(&schedData); err != nil {
		return nil, err
	}

	j := schedData.Data.Jadwal
	return &Schedule{
		City:    city,
		Date:    j.Tanggal,
		Fajr:    j.Subuh,
		Sunrise: j.Terbit,
		Dhuhr:   j.Dzuhur,
		Asr:     j.Ashar,
		Maghrib: j.Maghrib,
		Isha:    j.Isya,
	}, nil
}

func cleanTime(t string) string {
	parts := strings.Split(t, " ")
	return parts[0]
}
