package harvester

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// PrometheusClient queries Prometheus for pod metrics.
type PrometheusClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewPrometheusClient(baseURL string) *PrometheusClient {
	return &PrometheusClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (p *PrometheusClient) FetchPodMetrics(ctx context.Context, namespace, pod string) ([]models.MetricSeries, error) {
	queries := map[string]string{
		"cpu_usage": fmt.Sprintf(`rate(container_cpu_usage_seconds_total{namespace=%q,pod=%q,container!=""}[5m])`, namespace, pod),
		"memory":    fmt.Sprintf(`container_memory_working_set_bytes{namespace=%q,pod=%q,container!=""}`, namespace, pod),
	}

	var series []models.MetricSeries
	end := time.Now()
	start := end.Add(-10 * time.Minute)

	for name, query := range queries {
		samples, err := p.queryRange(ctx, query, start, end)
		if err != nil {
			continue
		}
		if len(samples) > 20 {
			samples = downsample(samples, 20)
		}
		series = append(series, models.MetricSeries{Name: name, Samples: samples})
	}
	return series, nil
}

func (p *PrometheusClient) queryRange(ctx context.Context, query string, start, end time.Time) ([]models.MetricSample, error) {
	u, err := url.Parse(p.baseURL + "/api/v1/query_range")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("query", query)
	q.Set("start", strconv.FormatInt(start.Unix(), 10))
	q.Set("end", strconv.FormatInt(end.Unix(), 10))
	q.Set("step", "60")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result promQueryResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result.Status != "success" || len(result.Data.Result) == 0 {
		return nil, fmt.Errorf("prometheus query returned no data")
	}

	var samples []models.MetricSample
	for _, pair := range result.Data.Result[0].Values {
		if len(pair) != 2 {
			continue
		}
		ts, _ := pair[0].(float64)
		valStr, _ := pair[1].(string)
		val, _ := strconv.ParseFloat(valStr, 64)
		samples = append(samples, models.MetricSample{Timestamp: int64(ts), Value: val})
	}
	return samples, nil
}

func downsample(samples []models.MetricSample, max int) []models.MetricSample {
	if len(samples) <= max {
		return samples
	}
	step := len(samples) / max
	if step < 1 {
		step = 1
	}
	out := make([]models.MetricSample, 0, max)
	for i := 0; i < len(samples); i += step {
		out = append(out, samples[i])
	}
	return out
}

type promQueryResult struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Values [][]any `json:"values"`
		} `json:"result"`
	} `json:"data"`
}
