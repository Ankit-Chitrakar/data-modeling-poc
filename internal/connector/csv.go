package connector

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
)

// CSVCredentials is the config blob for a "csv" connection.
// Path is relative to the connector's BaseDir and may be a directory
// (each *.csv inside it is a table) or a single .csv file.
type CSVCredentials struct {
	Path string `json:"path"`
}

// CSVConnector implements Connector, MetadataConnector and SourceConnector.
// All file access is confined to BaseDir (the mounted volume).
type CSVConnector struct {
	BaseDir string
}

func (c *CSVConnector) parse(creds json.RawMessage) (CSVCredentials, error) {
	var cc CSVCredentials
	if err := json.Unmarshal(creds, &cc); err != nil {
		return cc, apperrors.NewValidationError("csv: invalid config: " + err.Error())
	}
	if cc.Path == "" {
		return cc, apperrors.NewValidationError("csv: path is required")
	}
	return cc, nil
}

// absPath returns the absolute, confined path for the connection's configured
// Path without requiring it to exist.
func (c *CSVConnector) absPath(creds json.RawMessage) (string, error) {
	cc, err := c.parse(creds)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(c.BaseDir, filepath.Clean("/"+cc.Path))
	if !strings.HasPrefix(abs, filepath.Clean(c.BaseDir)) {
		return "", apperrors.NewValidationError("csv: path escapes base directory")
	}
	return abs, nil
}

// resolveRoot is absPath plus an existence check (for reads).
func (c *CSVConnector) resolveRoot(creds json.RawMessage) (string, error) {
	abs, err := c.absPath(creds)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil {
		return "", apperrors.NewValidationError("csv: path not found")
	}
	return abs, nil
}

// fileFor maps a TableRef back to a concrete .csv file path.
func (c *CSVConnector) fileFor(creds json.RawMessage, t TableRef) (string, error) {
	root, err := c.resolveRoot(creds)
	if err != nil {
		return "", err
	}
	info, _ := os.Stat(root)
	if info != nil && !info.IsDir() {
		return root, nil // single-file connection
	}
	f := filepath.Join(root, t.Name+".csv")
	if !strings.HasPrefix(f, filepath.Clean(root)) {
		return "", apperrors.NewValidationError("csv: table escapes base directory")
	}
	if _, err := os.Stat(f); err != nil {
		return "", apperrors.NewNotFoundError("csv: file not found for table " + t.Name)
	}
	return f, nil
}

func (c *CSVConnector) Test(ctx context.Context, creds json.RawMessage) error {
	_, err := c.absPath(creds) // valid config + confined path; folder may not exist yet
	return err
}

func (c *CSVConnector) ListTables(ctx context.Context, creds json.RawMessage) ([]TableRef, error) {
	root, err := c.absPath(creds)
	if err != nil {
		return nil, err
	}
	info, statErr := os.Stat(root)
	if statErr != nil {
		return []TableRef{}, nil // folder not created yet (no uploads) → no tables
	}
	if !info.IsDir() {
		name := strings.TrimSuffix(filepath.Base(root), ".csv")
		return []TableRef{{Name: name}}, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, apperrors.NewInternalError("csv: read dir failed", err)
	}
	var out []TableRef
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".csv") {
			continue
		}
		out = append(out, TableRef{Name: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))})
	}
	return out, nil
}

func (c *CSVConnector) GetSchema(ctx context.Context, creds json.RawMessage, t TableRef) ([]ColumnInfo, error) {
	header, _, err := c.read(creds, t, 0)
	if err != nil {
		return nil, err
	}
	out := make([]ColumnInfo, len(header))
	for i, h := range header {
		out[i] = ColumnInfo{Name: h, DataType: "text"} // CSV is untyped; everything is text
	}
	return out, nil
}

func (c *CSVConnector) Preview(ctx context.Context, creds json.RawMessage, t TableRef, limit int) ([]Row, error) {
	if limit <= 0 {
		limit = 10
	}
	header, records, err := c.read(creds, t, limit)
	if err != nil {
		return nil, err
	}
	return toRows(header, records, nil), nil
}

func (c *CSVConnector) Extract(ctx context.Context, creds json.RawMessage, t TableRef, columns []string) ([]Row, error) {
	header, records, err := c.read(creds, t, -1)
	if err != nil {
		return nil, err
	}
	return toRows(header, records, columns), nil
}

// read returns the header and up to `limit` data records (limit<0 = all, 0 = header only).
func (c *CSVConnector) read(creds json.RawMessage, t TableRef, limit int) ([]string, [][]string, error) {
	path, err := c.fileFor(creds, t)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, apperrors.NewInternalError("csv: open failed", err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, nil, apperrors.NewValidationError("csv: empty or unreadable file")
	}
	if limit == 0 {
		return header, nil, nil
	}
	var records [][]string
	for {
		if limit > 0 && len(records) >= limit {
			break
		}
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, apperrors.NewInternalError("csv: read failed", err)
		}
		records = append(records, rec)
	}
	return header, records, nil
}

// toRows maps records to Row maps, optionally projecting only `columns`.
func toRows(header []string, records [][]string, columns []string) []Row {
	want := map[string]bool{}
	for _, c := range columns {
		want[c] = true
	}
	out := make([]Row, 0, len(records))
	for _, rec := range records {
		m := make(Row, len(header))
		for i, h := range header {
			if len(columns) > 0 && !want[h] {
				continue
			}
			if i < len(rec) {
				m[h] = rec[i]
			} else {
				m[h] = nil
			}
		}
		out = append(out, m)
	}
	return out
}
