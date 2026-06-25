package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	bq "cloud.google.com/go/bigquery"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
)

// BigQueryCredentials is stored in connections.config for every "bigquery" connection.
// ClientID and ClientSecret are kept here so the connector can auto-refresh an
// expired access token without a round-trip to the user. In production, encrypt
// at rest (e.g. envelope encryption via KMS) before writing to the DB.
type BigQueryCredentials struct {
	ProjectID    string    `json:"project_id"`
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenExpiry  time.Time `json:"token_expiry"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"client_secret"`
}

// BigQueryConnector implements Connector, MetadataConnector, and SourceConnector.
// BigQuery is a source-only connector in this POC — it cannot be a gold target.
type BigQueryConnector struct{}

func (b *BigQueryConnector) parse(raw json.RawMessage) (BigQueryCredentials, error) {
	var c BigQueryCredentials
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, apperrors.NewValidationError("bigquery: invalid config: " + err.Error())
	}
	if c.ProjectID == "" {
		return c, apperrors.NewValidationError("bigquery: project_id is required")
	}
	if c.AccessToken == "" && c.RefreshToken == "" {
		return c, apperrors.NewValidationError("bigquery: no credentials — authenticate via Google OAuth")
	}
	return c, nil
}

// client builds an authenticated BigQuery client. If the access token is expired
// the oauth2 library will silently refresh it using the refresh token.
func (b *BigQueryConnector) client(ctx context.Context, c BigQueryCredentials) (*bq.Client, error) {
	tok := &oauth2.Token{
		AccessToken:  c.AccessToken,
		RefreshToken: c.RefreshToken,
		Expiry:       c.TokenExpiry,
	}
	oauthCfg := &oauth2.Config{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		Endpoint:     google.Endpoint,
		Scopes:       []string{bq.Scope},
	}
	ts := oauthCfg.TokenSource(ctx, tok)
	return bq.NewClient(ctx, c.ProjectID, option.WithTokenSource(ts))
}

// Test verifies connectivity by listing the first dataset.
func (b *BigQueryConnector) Test(ctx context.Context, raw json.RawMessage) error {
	c, err := b.parse(raw)
	if err != nil {
		return err
	}
	client, err := b.client(ctx, c)
	if err != nil {
		return apperrors.NewValidationError("bigquery: client error: " + err.Error())
	}
	defer client.Close()
	it := client.Datasets(ctx)
	if _, err := it.Next(); err != nil && err != iterator.Done {
		return apperrors.NewValidationError("bigquery: connection test failed: " + err.Error())
	}
	return nil
}

// ListTables returns every table across all datasets as TableRef{Schema:dataset, Name:table}.
func (b *BigQueryConnector) ListTables(ctx context.Context, raw json.RawMessage) ([]TableRef, error) {
	c, err := b.parse(raw)
	if err != nil {
		return nil, err
	}
	client, err := b.client(ctx, c)
	if err != nil {
		return nil, apperrors.NewValidationError("bigquery: " + err.Error())
	}
	defer client.Close()

	var refs []TableRef
	dit := client.Datasets(ctx)
	for {
		ds, err := dit.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, apperrors.NewInternalError("bigquery: list datasets", err)
		}
		tit := ds.Tables(ctx)
		for {
			tbl, err := tit.Next()
			if err == iterator.Done {
				break
			}
			if err != nil {
				return nil, apperrors.NewInternalError("bigquery: list tables in "+ds.DatasetID, err)
			}
			refs = append(refs, TableRef{Schema: ds.DatasetID, Name: tbl.TableID})
		}
	}
	return refs, nil
}

// GetSchema returns column names and types for one table.
func (b *BigQueryConnector) GetSchema(ctx context.Context, raw json.RawMessage, t TableRef) ([]ColumnInfo, error) {
	c, err := b.parse(raw)
	if err != nil {
		return nil, err
	}
	client, err := b.client(ctx, c)
	if err != nil {
		return nil, apperrors.NewValidationError("bigquery: " + err.Error())
	}
	defer client.Close()

	meta, err := client.Dataset(t.Schema).Table(t.Name).Metadata(ctx)
	if err != nil {
		return nil, apperrors.NewInternalError(fmt.Sprintf("bigquery: schema %s.%s", t.Schema, t.Name), err)
	}
	cols := make([]ColumnInfo, 0, len(meta.Schema))
	for _, f := range meta.Schema {
		cols = append(cols, ColumnInfo{Name: f.Name, DataType: bqType(f.Type)})
	}
	return cols, nil
}

// Preview returns up to limit rows from a table.
func (b *BigQueryConnector) Preview(ctx context.Context, raw json.RawMessage, t TableRef, limit int) ([]Row, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	c, err := b.parse(raw)
	if err != nil {
		return nil, err
	}
	client, err := b.client(ctx, c)
	if err != nil {
		return nil, apperrors.NewValidationError("bigquery: " + err.Error())
	}
	defer client.Close()
	sql := fmt.Sprintf("SELECT * FROM `%s.%s.%s` LIMIT %d", c.ProjectID, t.Schema, t.Name, limit)
	return b.runQuery(ctx, client, sql)
}

// Extract reads named columns from a source table. Empty columns = SELECT *.
// Called by the materialization pipeline — no LIMIT (reads all rows).
func (b *BigQueryConnector) Extract(ctx context.Context, raw json.RawMessage, t TableRef, columns []string) ([]Row, error) {
	c, err := b.parse(raw)
	if err != nil {
		return nil, err
	}
	client, err := b.client(ctx, c)
	if err != nil {
		return nil, apperrors.NewValidationError("bigquery: " + err.Error())
	}
	defer client.Close()

	cols := "*"
	if len(columns) > 0 {
		parts := make([]string, len(columns))
		for i, col := range columns {
			parts[i] = "`" + col + "`"
		}
		cols = strings.Join(parts, ", ")
	}
	sql := fmt.Sprintf("SELECT %s FROM `%s.%s.%s`", cols, c.ProjectID, t.Schema, t.Name)
	return b.runQuery(ctx, client, sql)
}

func (b *BigQueryConnector) runQuery(ctx context.Context, client *bq.Client, sql string) ([]Row, error) {
	q := client.Query(sql)
	it, err := q.Read(ctx)
	if err != nil {
		return nil, apperrors.NewInternalError("bigquery: query failed", err)
	}
	var rows []Row
	for {
		var vals map[string]bq.Value
		err := it.Next(&vals)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, apperrors.NewInternalError("bigquery: read row", err)
		}
		row := make(Row, len(vals))
		for k, v := range vals {
			row[k] = bqVal(v)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// bqType maps a BigQuery FieldType to the model's type vocabulary.
func bqType(t bq.FieldType) string {
	switch t {
	case bq.IntegerFieldType, bq.FloatFieldType, bq.NumericFieldType, bq.BigNumericFieldType:
		return "number"
	case bq.BooleanFieldType:
		return "boolean"
	case bq.DateFieldType, bq.DateTimeFieldType, bq.TimestampFieldType:
		return "date"
	default:
		return "string"
	}
}

// bqVal converts a BigQuery value to a plain Go interface{}.
func bqVal(v bq.Value) interface{} {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case []bq.Value:
		parts := make([]string, len(val))
		for i, item := range val {
			parts[i] = fmt.Sprintf("%v", bqVal(item))
		}
		return strings.Join(parts, ", ")
	case map[string]bq.Value:
		b, _ := json.Marshal(val)
		return string(b)
	default:
		return v
	}
}
