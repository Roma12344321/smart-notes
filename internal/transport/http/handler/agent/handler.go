//nolint:wrapcheck
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

const maxMessageLen = 4000

var errTextIsEmpty = errors.New("text is empty")

type Service interface {
	Chat(ctx context.Context, userID uuid.UUID, text string) ([]domain.AgentMessage, error)
	Messages(ctx context.Context, userID uuid.UUID) ([]domain.AgentMessage, error)
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

type chatRequest struct {
	Text string `json:"text"`
}

type messageResponse struct {
	ID        uuid.UUID   `json:"id"`
	UserID    uuid.UUID   `json:"userID"`
	Text      string      `json:"text"`
	IsBot     bool        `json:"isBot"`
	Sources   []uuid.UUID `json:"sources"`
	CreatedAt time.Time   `json:"createdAt"`
}

func newMessageResponse(msg domain.AgentMessage) messageResponse {
	sources := msg.Sources
	if sources == nil {
		sources = []uuid.UUID{}
	}

	return messageResponse{
		ID:        msg.ID,
		UserID:    msg.UserID,
		Text:      msg.Text,
		IsBot:     msg.IsBot,
		Sources:   sources,
		CreatedAt: msg.CreatedAt,
	}
}

// Chat принимает сообщение юзера, отвечает ботом по фактам графа и сохраняет оба
// @Summary      Сообщение агенту
// @Description  Ищет факты в графе пользователя и отвечает; оба сообщения сохраняются в историю чата
// @Tags         agent
// @Accept       json
// @Produce      json
// @Param        request  body      chatRequest                              true  "Сообщение"
// @Success      200      {object}  common.Response{data=[]messageResponse}  "Юзер-сообщение + ответ бота"
// @Failure      400      {object}  common.Response                          "Некорректное тело запроса"
// @Failure      401      {object}  common.Response                          "Не авторизован"
// @Failure      500      {object}  common.Response                          "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/agent/chat [post]
func (h *Handler) Chat(eCtx *echo.Context) error {
	authCtx, err := common.AuthFromContext(eCtx)
	if err != nil {
		return common.InternalServerError(err)
	}

	var req chatRequest
	if err := json.NewDecoder(eCtx.Request().Body).Decode(&req); err != nil {
		return common.BadRequestError(errors.New("invalid request body"))
	}

	if req.Text == "" {
		return common.BadRequestError(errTextIsEmpty)
	}
	if utf8.RuneCountInString(req.Text) > maxMessageLen {
		return common.BadRequestError(errors.New("text is too long"))
	}

	messages, err := h.service.Chat(eCtx.Request().Context(), authCtx.UserID, req.Text)
	if err != nil {
		return common.InternalServerError(err)
	}

	resp := make([]messageResponse, 0, len(messages))
	for _, msg := range messages {
		resp = append(resp, newMessageResponse(msg))
	}

	return eCtx.JSON(http.StatusOK, common.Response{Data: resp})
}

// Messages отдаёт историю чата юзера с агентом
// @Summary      История чата
// @Description  Все сообщения юзера и ответы бота по порядку
// @Tags         agent
// @Produce      json
// @Success      200  {object}  common.Response{data=[]messageResponse} "История чата"
// @Failure      401  {object}  common.Response                         "Не авторизован"
// @Failure      500  {object}  common.Response                         "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/agent/messages [get]
func (h *Handler) Messages(eCtx *echo.Context) error {
	authCtx, err := common.AuthFromContext(eCtx)
	if err != nil {
		return common.InternalServerError(err)
	}

	messages, err := h.service.Messages(eCtx.Request().Context(), authCtx.UserID)
	if err != nil {
		return common.InternalServerError(err)
	}

	resp := make([]messageResponse, 0, len(messages))
	for _, msg := range messages {
		resp = append(resp, newMessageResponse(msg))
	}

	return eCtx.JSON(http.StatusOK, common.Response{Data: resp})
}
