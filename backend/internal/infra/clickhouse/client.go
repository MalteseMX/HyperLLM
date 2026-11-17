package clickhouse

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MalteseMX/HyperLLM/backend/internal/domain"
	"github.com/MalteseMX/HyperLLM/backend/internal/infra/kafka"
)

var safeIdentPattern = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// RequestLogFilter specifies parameterized query filters for request_log.
type RequestLogFilter struct {
	WorkspaceID uuid.UUID
	ProjectID   *uuid.UUID
	Model       string
	Outcome     string
	From        *time.Time
	To          *time.Time
	Limit       int
	Offset      int
}

// RequestLogRow represents a single row queried from ClickHouse request_log.
type RequestLogRow struct {
	RequestID        uuid.UUID  `json:"request_id"`
	OccurredAt       time.Time  `json:"occurred_at"`
	WorkspaceID      uuid.UUID  `json:"workspace_id"`
	ProjectID        *uuid.UUID `json:"project_id"`
	APIKeyID         *uuid.UUID `json:"api_key_id"`
	WalletID         *uuid.UUID `json:"wallet_id"`
	InboundProtocol  string     `json:"inbound_protocol"`
	UpstreamProtocol *string    `json:"upstream_protocol"`
	Model            string     `json:"model"`
	ProviderID       *uuid.UUID `json:"provider_id"`
	ProviderModel    *string    `json:"provider_model"`
	Stream           bool       `json:"stream"`
	StatusCode       uint16     `json:"status_code"`
	Outcome          string     `json:"outcome"`
	ErrorType        *string    `json:"error_type"`
	TTFTMs           uint32     `json:"ttft_ms"`
	DurationMs       uint32     `json:"duration_ms"`
	InputTokens      uint64     `json:"input_tokens"`
	OutputTokens     uint64     `json:"output_tokens"`
	CacheReadTokens  uint64     `json:"cache_read_tokens"`
	CacheWriteTokens uint64     `json:"cache_write_tokens"`
	UsageSource      *string    `json:"usage_source"`
	Amount           string     `json:"amount"`
	Currency         *string    `json:"currency"`
	ZDR              bool       `json:"zdr"`
	RiskFlagged      bool       `json:"risk_flagged"`
	RetentionTier    string     `json:"retention_tier"`
	ArchiveKey       *string    `json:"archive_key"`
	ArchiveLength    uint32     `json:"archive_length"`
}

// RequestLogPointers holds the dual S3 micro-block pointers stored in ClickHouse.
type RequestLogPointers struct {
	RequestID                  uuid.UUID `json:"request_id"`
	WorkspaceID                uuid.UUID `json:"workspace_id"`
	OccurredAt                 time.Time `json:"occurred_at"`
	InboundProtocol            string    `json:"inbound_protocol"`
	UpstreamProtocol           *string   `json:"upstream_protocol"`
	Model                      string    `json:"model"`
	RetentionTier              string    `json:"retention_tier"`
	ZDR                        bool      `json:"zdr"`
	RiskFlagged                bool      `json:"risk_flagged"`
	ArchiveBucket              *string   `json:"archive_bucket"`
	ArchiveKey                 *string   `json:"archive_key"`
	ArchiveOffset              uint64    `json:"archive_offset"`
	ArchiveLength              uint32    `json:"archive_length"`
	ArchiveRecordOffset        uint32    `json:"archive_record_offset"`
	ArchiveRecordLength        uint32    `json:"archive_record_length"`
	RequestArchiveKey          *string   `json:"request_archive_key"`
	RequestArchiveOffset       uint64    `json:"request_archive_offset"`
	RequestArchiveLength       uint32    `json:"request_archive_length"`
	RequestArchiveRecordOffset uint32    `json:"request_archive_record_offset"`
	RequestArchiveRecordLength uint32    `json:"request_archive_record_length"`
}

// Client interacts with ClickHouse over its HTTP interface (:8123).
type Client struct {
	baseURL    string
	database   string
	user       string
	password   string
	httpClient *http.Client
}

// NewClient creates a ClickHouse HTTP client with strict database identifier validation.
func NewClient(baseURL, database, user, password string) (*Client, error) {
	trimmedURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedURL == "" {
		return nil, errors.New("clickhouse url is required")
	}
	parsed, err := url.Parse(trimmedURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid clickhouse url %q", baseURL)
	}
	db := strings.TrimSpace(database)
	if db == "" {
		db = "hyperllm"
	}
	if !safeIdentPattern.MatchString(db) {
		return nil, fmt.Errorf("invalid clickhouse database identifier %q", db)
	}

	return &Client{
		baseURL:  trimmedURL,
		database: db,
		user:     user,
		password: password,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}, nil
}

// Ping verifies ClickHouse HTTP readiness.
func (c *Client) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/ping", nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.WrapError(domain.ErrServiceUnavailable, "clickhouse unavailable", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return domain.NewError(domain.ErrServiceUnavailable, fmt.Sprintf("clickhouse ping status %d", resp.StatusCode))
	}
	return nil
}

// InsertRequestLogs gzip-compresses events as NDJSON and inserts them via FORMAT JSONEachRow.
func (c *Client) InsertRequestLogs(ctx context.Context, events []kafka.RequestLogEvent) error {
	if len(events) == 0 {
		return nil
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	enc := json.NewEncoder(gz)
	enc.SetEscapeHTML(false)
	for i := range events {
		if err := enc.Encode(&events[i]); err != nil {
			_ = gz.Close()
			return fmt.Errorf("encode request_log event: %w", err)
		}
	}
	if err := gz.Close(); err != nil {
		return fmt.Errorf("gzip request_log batch: %w", err)
	}

	params := url.Values{}
	params.Set("database", c.database)
	params.Set("date_time_input_format", "best_effort")
	params.Set("query", fmt.Sprintf("INSERT INTO %s.request_log FORMAT JSONEachRow", c.database))

	endpoint := c.baseURL + "/?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Content-Type", "application/x-ndjson")
	c.applyAuthHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.WrapError(domain.ErrServiceUnavailable, "clickhouse insert failed", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("clickhouse insert HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// QueryRequestLogs executes a parameterized ClickHouse query without COUNT(*),
// returning up to filter.Limit rows and whether more rows exist.
func (c *Client) QueryRequestLogs(ctx context.Context, filter RequestLogFilter) ([]RequestLogRow, bool, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	var where []string
	params := url.Values{}
	where = append(where, "workspace_id = {workspace_id:UUID}")
	params.Set("param_workspace_id", filter.WorkspaceID.String())

	if filter.ProjectID != nil {
		where = append(where, "project_id = {project_id:UUID}")
		params.Set("param_project_id", filter.ProjectID.String())
	}
	if m := strings.TrimSpace(filter.Model); m != "" {
		where = append(where, "model = {model:String}")
		params.Set("param_model", m)
	}
	if o := strings.TrimSpace(filter.Outcome); o != "" {
		where = append(where, "outcome = {outcome:String}")
		params.Set("param_outcome", o)
	}
	if filter.From != nil {
		where = append(where, "occurred_at >= {from_ts:DateTime64(3, 'UTC')}")
		params.Set("param_from_ts", filter.From.UTC().Format("2006-01-02 15:04:05.000"))
	}
	if filter.To != nil {
		where = append(where, "occurred_at <= {to_ts:DateTime64(3, 'UTC')}")
		params.Set("param_to_ts", filter.To.UTC().Format("2006-01-02 15:04:05.000"))
	}

	params.Set("param_limit_plus_one", strconv.Itoa(limit+1))
	params.Set("param_offset", strconv.Itoa(offset))

	query := fmt.Sprintf(`SELECT
		request_id, occurred_at, workspace_id, project_id, api_key_id, wallet_id,
		inbound_protocol, upstream_protocol, model, provider_id, provider_model,
		stream, status_code, outcome, error_type, ttft_ms, duration_ms,
		input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
		usage_source, amount, currency, zdr, risk_flagged, retention_tier,
		archive_key, archive_length
		FROM %s.request_log
		WHERE %s
		ORDER BY occurred_at DESC, request_id DESC
		LIMIT {limit_plus_one:UInt32} OFFSET {offset:UInt32}
		FORMAT JSONEachRow`,
		c.database,
		strings.Join(where, " AND "),
	)

	rows, err := streamClickHouseRows(ctx, c, query, params, func(line []byte) (RequestLogRow, error) {
		var row RequestLogRow
		if err := json.Unmarshal(line, &row); err != nil {
			return RequestLogRow{}, err
		}
		return row, nil
	})
	if err != nil {
		return nil, false, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// GetRequestLogPointers retrieves dual archive pointers for a specific request.
func (c *Client) GetRequestLogPointers(ctx context.Context, workspaceID, requestID uuid.UUID) (RequestLogPointers, error) {
	params := url.Values{}
	params.Set("param_workspace_id", workspaceID.String())
	params.Set("param_request_id", requestID.String())

	query := fmt.Sprintf(`SELECT
		request_id, workspace_id, occurred_at, inbound_protocol, upstream_protocol, model,
		retention_tier, zdr, risk_flagged,
		archive_bucket, archive_key, archive_offset, archive_length,
		archive_record_offset, archive_record_length,
		request_archive_key, request_archive_offset, request_archive_length,
		request_archive_record_offset, request_archive_record_length
		FROM %s.request_log FINAL
		WHERE workspace_id = {workspace_id:UUID}
		  AND request_id = {request_id:UUID}
		LIMIT 1
		FORMAT JSONEachRow`,
		c.database,
	)

	rows, err := streamClickHouseRows(ctx, c, query, params, func(line []byte) (RequestLogPointers, error) {
		var ptrs RequestLogPointers
		if err := json.Unmarshal(line, &ptrs); err != nil {
			return RequestLogPointers{}, err
		}
		return ptrs, nil
	})
	if err != nil {
		return RequestLogPointers{}, err
	}
	if len(rows) == 0 {
		return RequestLogPointers{}, domain.NewError(domain.ErrNotFound, "request log not found")
	}
	return rows[0], nil
}

func streamClickHouseRows[T any](ctx context.Context, c *Client, query string, params url.Values, decode func([]byte) (T, error)) ([]T, error) {
	params.Set("database", c.database)
	params.Set("output_format_json_quote_decimals", "1")
	params.Set("date_time_output_format", "iso")
	params.Set("query", query)

	endpoint := c.baseURL + "/?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	c.applyAuthHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, domain.WrapError(domain.ErrServiceUnavailable, "clickhouse query unavailable", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, domain.NewError(domain.ErrServiceUnavailable, fmt.Sprintf("clickhouse query HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	results := make([]T, 0)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		item, decErr := decode(line)
		if decErr != nil {
			return nil, fmt.Errorf("decode clickhouse row: %w", decErr)
		}
		results = append(results, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read clickhouse response: %w", err)
	}
	return results, nil
}

func (c *Client) applyAuthHeaders(req *http.Request) {
	if c.user != "" {
		req.Header.Set("X-ClickHouse-User", c.user)
	}
	if c.password != "" {
		req.Header.Set("X-ClickHouse-Key", c.password)
	}
}
