package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func RequestBodyLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		var maximum int64
		path := strings.TrimRight(c.Request.URL.Path, "/")
		switch path {
		case "/files/upload":
			maximum = 100 << 30
		case "/login/wallet/pera":
			maximum = 32768
		case "/settings/content/nft", "/nft/welcome/accept":
			maximum = 16384
		case "/settings/content/nft/registration":
			maximum = 8192
		case "/settings/content/nft/template", "/settings/content/nft/credentials":
			maximum = 2048
		case "/settings/content/nft/grants", "/settings/content/nft/retry", "/nft/welcome", "/nft/welcome/prepare":
			maximum = 1024
		default:
			c.Next()
			return
		}
		if c.Request.ContentLength > maximum {
			if path == "/files/upload" {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"status": "File size exceeds limit"})
				return
			}
			c.AbortWithStatus(http.StatusRequestEntityTooLarge)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maximum)
		c.Next()
	}
}
