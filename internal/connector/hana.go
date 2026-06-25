package connector

import (
	"context"
	"encoding/json"

	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
)

// HANAConnector is a slot for SAP HANA support. It is intentionally NOT
// registered in registry.go yet — a HANA instance is heavy/licensed and
// doesn't fit a normal docker-compose.
//
// To finish it:
//  1. add require github.com/SAP/go-hdb to go.mod
//  2. parse HANACredentials{Host, Port, User, Password} → "hdb://user:pass@host:port"
//  3. implement the SourceConnector methods with database/sql + the go-hdb driver
//     (ListTables/GetSchema via SYS.TABLES / SYS.TABLE_COLUMNS; Extract via SELECT)
//  4. uncomment the "hana" line in registry.go's Init.
//
// Implementing SourceConnector is enough — HANA is a source only; the gold
// target stays Postgres.
type HANAConnector struct{}

var errHANANotImplemented = apperrors.NewValidationError("hana connector not implemented in this POC")

func (h *HANAConnector) Test(ctx context.Context, creds json.RawMessage) error { return errHANANotImplemented }

func (h *HANAConnector) ListTables(ctx context.Context, creds json.RawMessage) ([]TableRef, error) {
	return nil, errHANANotImplemented
}

func (h *HANAConnector) GetSchema(ctx context.Context, creds json.RawMessage, t TableRef) ([]ColumnInfo, error) {
	return nil, errHANANotImplemented
}

func (h *HANAConnector) Preview(ctx context.Context, creds json.RawMessage, t TableRef, limit int) ([]Row, error) {
	return nil, errHANANotImplemented
}

func (h *HANAConnector) Extract(ctx context.Context, creds json.RawMessage, t TableRef, columns []string) ([]Row, error) {
	return nil, errHANANotImplemented
}
