package connector

import "github.com/fortii-ai/data-modeling-poc/pkg/apperrors"

var registry map[string]Connector

// Init registers all available connectors. csvBaseDir confines CSV reads to a
// single mounted directory. Called once from main.go before the server starts.
func Init(csvBaseDir string) {
	registry = map[string]Connector{
		"postgres": &PostgresConnector{},
		"csv":      &CSVConnector{BaseDir: csvBaseDir},
		"bigquery": &BigQueryConnector{},
		// "hana": &HANAConnector{}, // slot — see hana.go; needs github.com/SAP/go-hdb + a HANA instance
	}
}

// Get returns the Connector for connectorType.
func Get(connectorType string) (Connector, error) {
	if registry == nil {
		return nil, apperrors.NewValidationError("connector registry not initialized")
	}
	c, ok := registry[connectorType]
	if !ok {
		return nil, apperrors.NewValidationError("unsupported connector_type: " + connectorType)
	}
	return c, nil
}

// GetMetadata returns a MetadataConnector or a validation error if unsupported.
func GetMetadata(connectorType string) (MetadataConnector, error) {
	c, err := Get(connectorType)
	if err != nil {
		return nil, err
	}
	mc, ok := c.(MetadataConnector)
	if !ok {
		return nil, apperrors.NewValidationError("connector " + connectorType + " does not support schema discovery")
	}
	return mc, nil
}

// GetSource returns a SourceConnector (read side of materialization).
func GetSource(connectorType string) (SourceConnector, error) {
	c, err := Get(connectorType)
	if err != nil {
		return nil, err
	}
	sc, ok := c.(SourceConnector)
	if !ok {
		return nil, apperrors.NewValidationError("connector " + connectorType + " cannot be used as a data source")
	}
	return sc, nil
}

// GetGold returns a GoldConnector (write side / target). Postgres only today.
func GetGold(connectorType string) (GoldConnector, error) {
	c, err := Get(connectorType)
	if err != nil {
		return nil, err
	}
	gc, ok := c.(GoldConnector)
	if !ok {
		return nil, apperrors.NewValidationError("connector " + connectorType + " cannot be used as a gold target")
	}
	return gc, nil
}
