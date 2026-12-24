package httpapi

import (
	"errors"
	"net/http"

	"HitokotoGo/internal/auth"
	"HitokotoGo/internal/repository"

	"github.com/gin-gonic/gin"
)

type registerRequest struct {
	Username string `json:"username" binding:"required,min=3,max=24"`
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (s *Server) setupStatus(c *gin.Context) {
	count, err := s.users.CountUsers(c.Request.Context())
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "读取系统状态失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"setup_required": count == 0,
		"site_name":      s.settings.String("site.name"),
	})
}

func (s *Server) setup(c *gin.Context) {
	var request registerRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		abortError(c, http.StatusBadRequest, "validation_error", "用户名需为 3～24 位字母、数字或下划线；邮箱和至少 8 位密码必填")
		return
	}
	session, err := s.auth.Setup(c.Request.Context(), request.Username, request.Email, request.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrSetupCompleted):
			abortError(c, http.StatusConflict, "setup_completed", "系统已完成初始化，不能重复创建超级管理员")
		case errors.Is(err, auth.ErrConflict):
			abortError(c, http.StatusConflict, "account_exists", "邮箱或用户名已被使用")
		case errors.Is(err, auth.ErrInvalidInput):
			abortError(c, http.StatusBadRequest, "validation_error", "注册信息不符合要求")
		default:
			abortError(c, http.StatusInternalServerError, "internal_error", "初始化失败，请稍后再试")
		}
		return
	}
	c.JSON(http.StatusCreated, session)
}

func (s *Server) register(c *gin.Context) {
	count, err := s.users.CountUsers(c.Request.Context())
	if err != nil {
		abortError(c, http.StatusInternalServerError, "internal_error", "注册失败，请稍后再试")
		return
	}
	if count == 0 {
		abortError(c, http.StatusConflict, "setup_required", "请先访问 /setup 完成系统初始化")
		return
	}
	if !s.settings.Bool("auth.allow_register") {
		abortError(c, http.StatusForbidden, "registration_disabled", "当前已关闭新用户注册")
		return
	}
	var request registerRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		abortError(c, http.StatusBadRequest, "validation_error", "用户名需为 3～24 位字母、数字或下划线；邮箱和至少 8 位密码必填")
		return
	}
	session, err := s.auth.Register(c.Request.Context(), request.Username, request.Email, request.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrSetupRequired):
			abortError(c, http.StatusConflict, "setup_required", "请先访问 /setup 完成系统初始化")
		case errors.Is(err, auth.ErrConflict):
			abortError(c, http.StatusConflict, "account_exists", "邮箱或用户名已被使用")
		case errors.Is(err, auth.ErrInvalidInput):
			abortError(c, http.StatusBadRequest, "validation_error", "注册信息不符合要求")
		default:
			abortError(c, http.StatusInternalServerError, "internal_error", "注册失败，请稍后再试")
		}
		return
	}
	c.JSON(http.StatusCreated, session)
}

func (s *Server) login(c *gin.Context) {
	var request loginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		abortError(c, http.StatusBadRequest, "validation_error", "请输入有效的邮箱和密码")
		return
	}
	session, err := s.auth.Login(c.Request.Context(), request.Email, request.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			abortError(c, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
		} else {
			abortError(c, http.StatusInternalServerError, "internal_error", "登录失败，请稍后再试")
		}
		return
	}
	c.JSON(http.StatusOK, session)
}

func (s *Server) me(c *gin.Context) {
	user, err := s.auth.ByID(c.Request.Context(), currentUserID(c))
	if err != nil {
		if repository.IsNotFound(err) {
			abortError(c, http.StatusUnauthorized, "invalid_token", "账户不存在")
		} else {
			abortError(c, http.StatusInternalServerError, "internal_error", "读取账户失败")
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}
