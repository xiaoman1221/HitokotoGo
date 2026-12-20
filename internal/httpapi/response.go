package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type errorEnvelope struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func abortError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": errorEnvelope{Code: code, Message: message}})
}

type officialError struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Data    []any  `json:"data"`
	TS      int64  `json:"ts"`
}

func officialFailure(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, officialError{
		Status: status, Message: message, Data: []any{}, TS: time.Now().UnixMilli(),
	})
}

func notFound(c *gin.Context) {
	abortError(c, http.StatusNotFound, "not_found", "资源不存在")
}
