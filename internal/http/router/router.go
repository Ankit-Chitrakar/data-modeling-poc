package router

import (
	"net/http"

	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/internal/http/handler"
	"github.com/fortii-ai/data-modeling-poc/pkg/config"
	"github.com/gin-gonic/gin"
)

type Router struct {
	engine *gin.Engine
}

func NewRouter(
	connService ports.ConnectionService,
	assetService ports.ConnectionAssetService,
	modelService ports.ModelService,
	mappingService ports.FieldAttributeMappingService,
	matService ports.MaterializationService,
	schedService ports.ScheduleService,
	bqCfg config.BigQueryConfig,
	connRepo ports.ConnectionRepository,
) *Router {
	engine := gin.Default()
	engine.Use(cors())

	connH := handler.NewConnectionHandler(connService, assetService)
	modelH := handler.NewModelHandler(modelService)
	mapH := handler.NewMappingHandler(mappingService)
	pipeH := handler.NewPipelineHandler(matService)
	schedH := handler.NewScheduleHandler(schedService)
	oauthH := handler.NewOAuthHandler(bqCfg, connRepo, assetService)

	engine.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "healthy"}) })
	engine.GET("/ready", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ready"}) })

	v1 := engine.Group("/api/v1")

	conns := v1.Group("/connections")
	{
		conns.POST("", connH.CreateConnection)
		conns.GET("", connH.ListConnections)
		conns.GET("/:connection_id", connH.GetConnection)
		conns.DELETE("/:connection_id", connH.DeleteConnection)
		conns.POST("/:connection_id/test", connH.TestConnection)
		conns.POST("/:connection_id/sync", connH.SyncAll)
		conns.POST("/:connection_id/upload", connH.UploadCSV)
		conns.GET("/:connection_id/assets", connH.ListAssets)
		conns.GET("/:connection_id/preview", connH.PreviewTable)
		conns.GET("/:connection_id/relationships", connH.ListRelationships)
	}

	v1.GET("/connection-assets/:asset_id/attributes", connH.ListAttributes)

	rels := v1.Group("/asset-relationships")
	{
		rels.POST("", connH.CreateRelationship)
		rels.DELETE("/:relationship_id", connH.DeleteRelationship)
	}

	models := v1.Group("/models")
	{
		models.POST("", modelH.CreateModel)
		models.GET("", modelH.ListModels)
		models.GET("/:model_id", modelH.GetModel)
		models.PUT("/:model_id", modelH.UpdateModel)
		models.DELETE("/:model_id", modelH.DeleteModel)
		models.POST("/:model_id/fields", modelH.CreateModelField)
		models.GET("/:model_id/fields", modelH.ListModelFields)
		models.GET("/:model_id/catalog", mapH.GetCatalogByModelID)
		models.POST("/:model_id/preview", pipeH.Preview)
		models.POST("/:model_id/materialize", pipeH.Materialize)
		models.POST("/:model_id/data", pipeH.BrowseMaterialized)
		models.GET("/:model_id/data/:identity_value", pipeH.GetMaterializedRecord)
		models.PUT("/:model_id/schedule", schedH.UpsertSchedule)
		models.GET("/:model_id/schedule", schedH.GetSchedule)
		models.DELETE("/:model_id/schedule", schedH.DeleteSchedule)
		models.POST("/:model_id/schedule/trigger", schedH.TriggerNow)
	}

	v1.GET("/materialized-outputs", pipeH.ListMaterializedOutputs)

	oauth := v1.Group("/oauth/bigquery")
	{
		oauth.GET("/config", oauthH.Config)
		oauth.GET("/start", oauthH.Start)
		oauth.GET("/callback", oauthH.Callback)
	}

	fields := v1.Group("/model-fields")
	{
		fields.GET("/:field_id", modelH.GetModelField)
		fields.PUT("/:field_id", modelH.UpdateModelField)
		fields.DELETE("/:field_id", modelH.DeleteModelField)
		fields.GET("/:field_id/mappings", mapH.ListMappingsByFieldID)
	}

	maps := v1.Group("/field-attribute-mappings")
	{
		maps.POST("", mapH.CreateMapping)
		maps.DELETE("/:mapping_id", mapH.DeleteMapping)
	}

	return &Router{engine: engine}
}

func (r *Router) Start(addr string) error { return r.engine.Run(addr) }

// cors is wide open for the POC — tighten before production.
func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
