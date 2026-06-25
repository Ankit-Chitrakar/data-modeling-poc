package appresponse

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Meta carries pagination metadata for list responses.
type Meta struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"data": data})
}

func OKList(c *gin.Context, data any, meta Meta) {
	c.JSON(http.StatusOK, gin.H{"data": data, "meta": meta})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{"data": data})
}

func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}
