package consolehttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/MalteseMX/HyperLLM/backend/internal/service/auth"
	"github.com/MalteseMX/HyperLLM/backend/internal/transport/ginx"
)

type loginRequest struct {
	Email        string `json:"email" binding:"required"`
	Password     string `json:"password" binding:"required"`
	TOTPCode     string `json:"totp_code"`
	RecoveryCode string `json:"recovery_code"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type confirmTOTPRequest struct {
	Code string `json:"code" binding:"required"`
}

type updateMeRequest struct {
	DisplayName *string `json:"display_name"`
}

type totpSetupDTO struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

type recoveryCodesDTO struct {
	Codes []string `json:"codes"`
}

func (s *server) login(c *gin.Context) {
	var body loginRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	pair, err := s.auth.Login(c.Request.Context(), auth.LoginInput{
		Email:        body.Email,
		Password:     body.Password,
		TOTPCode:     body.TOTPCode,
		RecoveryCode: body.RecoveryCode,
	})
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapTokens(pair))
}

func (s *server) refresh(c *gin.Context) {
	var body refreshRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	pair, err := s.auth.Refresh(c.Request.Context(), body.RefreshToken)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapTokens(pair))
}

func (s *server) logout(c *gin.Context) {
	if err := s.auth.Logout(c.Request.Context(), ginx.GetBearerToken(c)); err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK[any](c, http.StatusOK, nil)
}

func (s *server) setupTOTP(c *gin.Context) {
	userAcc, _ := ginx.GetUserPrincipal(c)
	setup, err := s.auth.SetupTOTP(c.Request.Context(), userAcc.ID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, totpSetupDTO{
		Secret:     setup.Secret,
		OTPAuthURI: setup.OTPAuthURI,
	})
}

func (s *server) confirmTOTP(c *gin.Context) {
	var body confirmTOTPRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	userAcc, _ := ginx.GetUserPrincipal(c)
	codes, err := s.auth.ConfirmTOTP(c.Request.Context(), userAcc.ID, body.Code)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, recoveryCodesDTO{Codes: codes})
}

func (s *server) regenerateRecoveryCodes(c *gin.Context) {
	userAcc, _ := ginx.GetUserPrincipal(c)
	codes, err := s.auth.RegenerateRecoveryCodes(c.Request.Context(), userAcc.ID)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, recoveryCodesDTO{Codes: codes})
}

func (s *server) getMe(c *gin.Context) {
	userAcc, _ := ginx.GetUserPrincipal(c)
	ginx.OK(c, http.StatusOK, mapUser(userAcc))
}

func (s *server) updateMe(c *gin.Context) {
	var body updateMeRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		ginx.BindError(c, err)
		return
	}
	userAcc, _ := ginx.GetUserPrincipal(c)
	updated, err := s.tenants.UpdateProfile(c.Request.Context(), s.actor(c), userAcc.ID, body.DisplayName)
	if err != nil {
		ginx.WriteDomainError(c, s.logger, err)
		return
	}
	ginx.OK(c, http.StatusOK, mapUser(updated))
}
