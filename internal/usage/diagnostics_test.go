package usage

import (
	"fmt"
	"net/url"
	"reflect"
	"testing"
	"time"
)

func TestQualityPercentilesAndFailureDrilldown(t *testing.T) {
	store, _ := testStore(t)
	const key = "sk-diagnostics-test-client"
	statuses := map[int]int{1: 429, 2: 500, 3: 503, 4: 403, 5: 302, 21: 0}
	for i := 1; i <= 21; i++ {
		record := sample(fmt.Sprint(i), key, "codex")
		record.Latency = time.Duration(i*100) * time.Millisecond
		record.TTFT = time.Duration(i*10) * time.Millisecond
		record.Stream = i%4 == 0
		record.Failure.StatusCode, record.Failed = statuses[i]
		if i == 21 {
			record.Latency = 0
		}
		ingest(t, store, record)
	}
	foreign := sample("foreign", "sk-other-test-client", "gemini")
	foreign.Failed, foreign.Failure.StatusCode = true, 504
	ingest(t, store, foreign)

	f := window(t)
	f.Client = store.ClientID(key, "", true)
	quality, err := store.Quality(f)
	if err != nil {
		t.Fatal(err)
	}
	if quality.Latency.Samples != 20 || quality.Latency.P95MS == nil || *quality.Latency.P95MS != 1900 {
		t.Fatalf("unexpected latency percentile: %+v", quality.Latency)
	}
	if quality.TTFT.Samples != 5 || quality.TTFT.P95MS == nil || *quality.TTFT.P95MS != 200 {
		t.Fatalf("unexpected streaming TTFT percentile: %+v", quality.TTFT)
	}
	want := []FailureGroup{{"5xx", 2}, {"429", 1}, {"other_4xx", 1}, {"other_http", 1}, {"unknown", 1}}
	if !reflect.DeepEqual(quality.Failures, want) {
		t.Fatalf("failure buckets = %+v, want %+v", quality.Failures, want)
	}
	f.FailureBucket = "5xx"
	result, count, err := store.Events(f)
	if err != nil || count != 2 || len(result) != 2 || result[0].Status != 503 || result[1].Status != 500 {
		t.Fatalf("5xx drilldown = %+v; %d; %v", result, count, err)
	}
	f.Provider = "gemini"
	quality, err = store.Quality(f)
	if err != nil || quality.Latency.P95MS != nil || quality.TTFT.P95MS != nil || len(quality.Failures) != 0 {
		t.Fatalf("empty range must return no percentiles or failures: %+v %v", quality, err)
	}
	for _, params := range []url.Values{
		{"failure_bucket": {"4xx"}},
		{"failure_bucket": {"429"}, "status": {"success"}},
	} {
		if _, err := ParseFilter(params, time.Now(), "Asia/Shanghai"); err == nil {
			t.Fatalf("accepted invalid filters: %v", params)
		}
	}
}

func TestTopClientModelsRanksTokensWithinCurrentFilters(t *testing.T) {
	store, _ := testStore(t)
	const key = "sk-test-models-client"
	for i := 1; i <= 6; i++ {
		record := sample(fmt.Sprint(i), key, "codex")
		record.Model = fmt.Sprintf("model-%d", i)
		record.Detail.TotalTokens = int64(i * 100)
		ingest(t, store, record)
	}
	gemini := sample("gemini-model", key, "gemini")
	gemini.Model, gemini.Detail.TotalTokens = "model-6", 700
	ingest(t, store, gemini)
	other := sample("other-client", "sk-foreign-models-client", "codex")
	other.Model, other.Detail.TotalTokens = "model-6", 10000
	ingest(t, store, other)

	f := window(t)
	f.Client = store.ClientID(key, "", true)
	models, err := store.TopClientModels(f)
	if err != nil || len(models) != 5 || models[0] != (ModelUsage{"gemini", "model-6", 1, 700}) || models[1] != (ModelUsage{"codex", "model-6", 1, 600}) || models[4].Total != 300 {
		t.Fatalf("unexpected models: %+v %v", models, err)
	}
	f.Provider = "codex"
	models, err = store.TopClientModels(f)
	if err != nil || len(models) != 5 || models[0].Total != 600 || models[4].Total != 200 {
		t.Fatalf("provider filter leaked: %+v %v", models, err)
	}
}
