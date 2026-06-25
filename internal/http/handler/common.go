package handler

import (
	"encoding/json"
	"strconv"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/gin-gonic/gin"
)

func paginationParams(c *gin.Context) (limit, offset int) {
	limit, offset = 20, 0
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 {
		limit = v
	}
	if v, err := strconv.Atoi(c.Query("offset")); err == nil && v >= 0 {
		offset = v
	}
	return
}

// redactConfig masks secret keys before returning a connection's config to a client.
func redactConfig(raw json.RawMessage) json.RawMessage {
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return json.RawMessage(`{}`)
	}
	for _, k := range []string{"password", "secret", "token"} {
		if _, ok := m[k]; ok {
			m[k] = "***"
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return out
}

func connectionToResponse(c *domain.Connection) *dto.ConnectionResponse {
	return &dto.ConnectionResponse{
		ID:            c.ID.String(),
		AccountID:     c.AccountID.String(),
		Name:          c.Name,
		Description:   c.Description,
		ConnectorType: c.ConnectorType,
		Config:        redactConfig(c.Config),
		CreatedAt:     c.CreatedAt.String(),
		UpdatedAt:     c.UpdatedAt.String(),
	}
}

func assetToResponse(a *domain.ConnectionAsset) *dto.ConnectionAssetResponse {
	return &dto.ConnectionAssetResponse{
		ID:           a.ID.String(),
		ConnectionID: a.ConnectionID.String(),
		Name:         a.Name,
		AssetType:    a.AssetType,
		SchemaName:   a.SchemaName,
		Path:         a.Path,
		CreatedAt:    a.CreatedAt.String(),
		UpdatedAt:    a.UpdatedAt.String(),
	}
}

func attributeToResponse(a *domain.AssetAttribute) *dto.AssetAttributeResponse {
	return &dto.AssetAttributeResponse{
		ID:                a.ID.String(),
		ConnectionAssetID: a.ConnectionAssetID.String(),
		Name:              a.Name,
		DataType:          a.DataType,
		CreatedAt:         a.CreatedAt.String(),
		UpdatedAt:         a.UpdatedAt.String(),
	}
}

func modelToResponse(m *domain.Model) *dto.ModelResponse {
	resp := &dto.ModelResponse{
		ID:              m.ID.String(),
		AccountID:       m.AccountID.String(),
		Name:            m.Name,
		Description:     m.Description,
		IsSystemDefined: m.IsSystemDefined,
		CreatedAt:       m.CreatedAt.String(),
		UpdatedAt:       m.UpdatedAt.String(),
	}
	if m.ParentModelID != nil {
		s := m.ParentModelID.String()
		resp.ParentModelID = &s
	}
	return resp
}

func modelFieldToResponse(f *domain.ModelField) *dto.ModelFieldResponse {
	return &dto.ModelFieldResponse{
		ID:            f.ID.String(),
		ModelID:       f.ModelID.String(),
		Name:          f.Name,
		DataType:      f.DataType,
		IsRequired:    f.IsRequired,
		IsIdentityKey: f.IsIdentityKey,
		Rules:         f.Rules,
		CreatedAt:     f.CreatedAt.String(),
		UpdatedAt:     f.UpdatedAt.String(),
	}
}

func mappingToResponse(m *domain.FieldAttributeMapping) *dto.FieldAttributeMappingResponse {
	return &dto.FieldAttributeMappingResponse{
		ID:          m.ID.String(),
		FieldID:     m.FieldID.String(),
		AttributeID: m.AttributeID.String(),
		CreatedAt:   m.CreatedAt.String(),
	}
}

func relationshipToResponse(r *domain.AssetRelationship) *dto.AssetRelationshipResponse {
	return &dto.AssetRelationshipResponse{
		ID:           r.ID.String(),
		ConnectionID: r.ConnectionID.String(),
		FromAssetID:  r.FromAssetID.String(),
		FromTable:    r.FromTable,
		FromColumn:   r.FromColumn,
		ToAssetID:    r.ToAssetID.String(),
		ToTable:      r.ToTable,
		ToColumn:     r.ToColumn,
		CreatedAt:    r.CreatedAt.String(),
	}
}

func catalogToResponse(v *domain.CatalogMappingView) *dto.CatalogMappingViewResponse {
	return &dto.CatalogMappingViewResponse{
		ID:                v.ID.String(),
		FieldID:           v.FieldID.String(),
		FieldName:         v.FieldName,
		FieldDataType:     v.FieldDataType,
		IsIdentityKey:     v.IsIdentityKey,
		Rules:             v.Rules,
		AttributeID:       v.AttributeID.String(),
		AttributeName:     v.AttributeName,
		AttributeDataType: v.AttributeDataType,
		AssetID:           v.AssetID.String(),
		AssetName:         v.AssetName,
		AssetSchema:       v.AssetSchema,
		AssetPath:         v.AssetPath,
		ConnectionID:      v.ConnectionID.String(),
		ConnectorType:     v.ConnectorType,
		CreatedAt:         v.CreatedAt.String(),
	}
}
