package httpapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"

	"HitokotoGo/internal/quote"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/encoding/simplifiedchinese"
)

const (
	defaultMinLength = 0
	defaultMaxLength = 30
)

var callbackPattern = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(?:\.[A-Za-z_$][A-Za-z0-9_$]*)*$`)

func (s *Server) quote(c *gin.Context) {
	query := c.Request.URL.Query()
	minLength := parseLength(query.Get("min_length"), defaultMinLength)
	maxLength := parseLength(query.Get("max_length"), defaultMaxLength)
	if maxLength < minLength {
		officialFailure(c, http.StatusBadRequest, "`max_length` 不能小于 `min_length`！")
		return
	}
	favoriteUUIDs, keyOK := s.resolveQuoteKey(c, s.settings.Bool("api.require_key"))
	if !keyOK {
		return
	}
	var sentence quote.Sentence
	var ok bool
	if len(favoriteUUIDs) > 0 {
		sentence, ok = s.quotes.SelectFrom(favoriteUUIDs, query["c"], minLength, maxLength)
	}
	if !ok {
		sentence, ok = s.quotes.SelectRandom(query["c"], minLength, maxLength)
	}
	if !ok {
		officialFailure(c, http.StatusBadRequest, "很抱歉，没有分类有句子符合长度区间。")
		return
	}

	charset := query.Get("charset")
	switch query.Get("encode") {
	case "text":
		writeEncoded(c, []byte(sentence.Hitokoto), "text/plain", charset)
	case "js":
		selector := query.Get("select")
		if selector == "" {
			selector = ".hitokoto"
		}
		selJSON, _ := json.Marshal(selector)
		textJSON, _ := json.Marshal(sentence.Hitokoto)
		script := "(function hitokoto(){var hitokoto=" + string(textJSON) +
			";var dom=null;try{dom=document.querySelector(" + string(selJSON) +
			")}catch(e){}if(dom){dom.innerText=hitokoto;}})()"
		writeEncoded(c, []byte(script), "application/javascript", charset)
	default:
		body, err := json.Marshal(sentence)
		if err != nil {
			officialFailure(c, http.StatusInternalServerError, "服务器繁忙，请稍后再试。")
			return
		}
		contentType := "application/json"
		callback := query.Get("callback")
		if callback != "" && callbackPattern.MatchString(callback) {
			wrapped, _ := json.Marshal(string(body))
			body = []byte(";" + callback + "(" + string(wrapped) + ");")
			contentType = "application/javascript"
		}
		writeEncoded(c, body, contentType, charset)
	}
}

func parseLength(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if n < 0 {
		return 0
	}
	return n
}

func writeEncoded(c *gin.Context, body []byte, contentType, charset string) {
	if charset == "gbk" {
		if encoded, err := simplifiedchinese.GBK.NewEncoder().Bytes(body); err == nil {
			c.Data(http.StatusOK, contentType+"; charset=gbk", encoded)
			return
		}
	}
	c.Data(http.StatusOK, contentType+"; charset=utf-8", body)
}

type categoriesResponse struct {
	Data []quote.Category `json:"data"`
}

func (s *Server) categories(c *gin.Context) {
	c.JSON(http.StatusOK, categoriesResponse{Data: s.quotes.Categories()})
}

func (s *Server) sentence(c *gin.Context) {
	sentence, ok := s.quotes.ByUUID(c.Param("uuid"))
	if !ok {
		notFound(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sentence})
}
