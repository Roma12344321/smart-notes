//nolint:wrapcheck
package centrifugo

import (
	"context"
	"net/http"
	"uuid"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

type Service interface {
	Token(ctx context.Context, userID uuid.UUID) (string, error)
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

type tokenResponse struct {
	Token string `json:"token"`
}

// Token выдаёт connection-токен для подключения к Centrifugo
// @Summary      Токен для Centrifugo
// @Description  Возвращает JWT, подписанный ключом центрифуги, для websocket-коннекта клиента
// @Tags         centrifugo
// @Produce      json
// @Success      200  {object}  common.Response{data=tokenResponse} "Токен подключения"
// @Failure      401  {object}  common.Response                    "Не авторизован"
// @Failure      500  {object}  common.Response                    "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/centrifugo/token [get]
func (h *Handler) Token(eCtx *echo.Context) error {
	authCtx, err := common.AuthFromContext(eCtx)
	if err != nil {
		return common.InternalServerError(err)
	}

	token, err := h.service.Token(eCtx.Request().Context(), authCtx.UserID)
	if err != nil {
		return common.InternalServerError(err)
	}

	return eCtx.JSON(http.StatusOK, common.Response{Data: tokenResponse{Token: token}})
}
