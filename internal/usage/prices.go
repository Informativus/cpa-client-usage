package usage

import (
	"errors"
	"math"
	"strings"
)

// Prices are current estimates, not historical invoices. An absent rate is not zero.
type ModelPrice struct {
	Provider   string   `json:"provider"`
	Model      string   `json:"model"`
	Input      *float64 `json:"input"`
	Cached     *float64 `json:"cached"`
	CacheWrite *float64 `json:"cache_write"`
	Output     *float64 `json:"output"`
}

const priceSchema = `CREATE TABLE IF NOT EXISTS model_prices(
 provider TEXT NOT NULL, model TEXT NOT NULL,
 input REAL CHECK(input>=0), cached REAL CHECK(cached>=0), cache_write REAL CHECK(cache_write>=0), output REAL CHECK(output>=0),
 PRIMARY KEY(provider,model)) WITHOUT ROWID`
const priceJoin = ` LEFT JOIN model_prices p ON p.provider=e.provider AND p.model=e.model `

func (s *Store) Prices() ([]ModelPrice, error) {
	rows, err := s.reader.Query(`SELECT e.provider,e.model,p.input,p.cached,p.cache_write,p.output FROM (SELECT DISTINCT e.provider,e.model FROM ` + s.source() + `) e` + priceJoin + ` ORDER BY e.provider,e.model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	prices := []ModelPrice{}
	for rows.Next() {
		var p ModelPrice
		if err := rows.Scan(&p.Provider, &p.Model, &p.Input, &p.Cached, &p.CacheWrite, &p.Output); err != nil {
			return nil, err
		}
		prices = append(prices, p)
	}
	return prices, rows.Err()
}

// Published standard rates (USD per million tokens, short context), checked 2026-12-23:
// developers.openai.com/api/docs/pricing; Kimi list prices from public trackers.
// The image models use the text input rate because modality is not recorded.
const priceSeedVersion = 1
const priceSeed = `INSERT INTO model_prices(provider,model,input,cached,output) VALUES
 ('codex','gpt-6.3-astra',8,0.4,40),
 ('codex','gpt-6-sol',2,0.2,10),
 ('codex','gpt-image-2',5,1.25,30),
 ('codex','gpt-image-2.5',5,1.25,30),
 ('kimi','kimi-k3',3,0.3,15),
 ('kimi','kimi-k3.1-pro',2,0.2,10)
 ON CONFLICT DO NOTHING`

// seedPrices runs once per seed version, so edited or cleared prices stay as set.
func (s *Store) seedPrices() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var done bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM metadata WHERE key='price_seed' AND value>=?)", priceSeedVersion).Scan(&done); err != nil || done {
		return err
	}
	if _, err = tx.Exec(priceSeed); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO metadata(key,value) VALUES('price_seed',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", priceSeedVersion); err != nil {
		return err
	}
	return tx.Commit()
}

var ErrInvalidPrice = errors.New("invalid model price")

func (s *Store) SetPrice(p ModelPrice) error {
	if strings.TrimSpace(p.Provider) == "" || strings.TrimSpace(p.Model) == "" {
		return ErrInvalidPrice
	}
	for _, r := range []*float64{p.Input, p.Cached, p.CacheWrite, p.Output} {
		if r != nil && (*r < 0 || *r > 1e12 || math.IsNaN(*r)) {
			return ErrInvalidPrice
		}
	}
	if p.Input == nil && p.Cached == nil && p.CacheWrite == nil && p.Output == nil {
		_, err := s.db.Exec(`DELETE FROM model_prices WHERE provider=? AND model=?`, p.Provider, p.Model)
		return err
	}
	result, err := s.db.Exec(`INSERT INTO model_prices(provider,model,input,cached,cache_write,output) SELECT ?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM `+s.source()+` WHERE e.provider=? AND e.model=?) ON CONFLICT(provider,model) DO UPDATE SET input=excluded.input,cached=excluded.cached,cache_write=excluded.cache_write,output=excluded.output`, p.Provider, p.Model, p.Input, p.Cached, p.CacheWrite, p.Output, p.Provider, p.Model)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrInvalidPrice
	}
	return err
}

// Only providers with known accounting semantics may be estimated. Codex reports
// cache hits within input, and reasoning within output; Kimi's prompt_tokens also
// include cached_tokens. Do not interpret another
// provider's similarly named counters as disjoint or inclusive by coincidence.
const providerSemanticsSQL = `CASE WHEN e.provider IN ('codex','kimi') THEN 'inclusive' END`

func costAggregate(daily, scaled bool) string {
	quality, calls := uncertainCacheReadSQL+`=0 AND `+incompleteUsageSQL+`=0`, `1`
	if daily {
		quality, calls = `e.uncertain=0 AND e.incomplete=0`, `e.calls`
	}
	valid := providerSemanticsSQL + `='inclusive' AND e.missing_usage<` + calls + ` AND ` + quality + ` AND e.total=e.input+e.output AND e.cache_read<=e.input AND e.reasoning<=e.output AND p.provider IS NOT NULL AND (e.input=e.cache_read OR p.input IS NOT NULL) AND (e.cache_read=0 OR p.cached IS NOT NULL) AND (e.cache_write=0 OR p.cache_write IS NOT NULL) AND (e.output=0 OR p.output IS NOT NULL)`
	value := `((e.input-e.cache_read)*COALESCE(p.input,0.0)+e.cache_read*COALESCE(p.cached,0.0)+e.cache_write*COALESCE(p.cache_write,0.0)+e.output*COALESCE(p.output,0.0))/1000000.0`
	// Missing callbacks add no tokens: charge the other callbacks in a compact
	// row. They are reported separately as missing_usage, not as unpriced. Other
	// flags affect the whole row.
	billable := `(` + calls + `-e.missing_usage)`
	cost := `SUM(CASE WHEN ` + valid + ` THEN ` + value + ` END)`
	if scaled {
		cost += `/COALESCE(dv.divisor,1)`
	}
	return `,` + cost + `,COALESCE(SUM(CASE WHEN ` + valid + ` THEN 0 ELSE ` + billable + ` END),0)`
}
