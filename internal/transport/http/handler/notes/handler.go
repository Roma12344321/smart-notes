//nolint:wrapcheck,varnamelen
package notes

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

const maxNoteNameLen = 255

var (
	errNoteNameIsEmpty   = errors.New("notes name is empty")
	errNoteNameIsTooLong = errors.New("notes name is too long")
)

type Service interface {
	CreateNote(ctx context.Context, userID uuid.UUID, name, text string, fileIDs []uuid.UUID) (domain.Note, error)
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

type createNoteRequest struct {
	Name    string      `json:"name"`
	Text    string      `json:"text"`
	FileIDs []uuid.UUID `json:"fileIDs"`
}

type NoteResponse struct {
	ID        uuid.UUID   `json:"id"`
	Name      string      `json:"name"`
	FileIDs   []uuid.UUID `json:"fileIDs"`
	Text      string      `json:"text"`
	CreatedAt time.Time   `json:"createdAt"`
	UserID    uuid.UUID   `json:"userID"`
}

// CreateNote создаёт заметку и публикует событие в Kafka
// @Summary      Создание заметки
// @Description  Сохраняет заметку, привязывает загруженные файлы и публикует событие CreateNote
// @Tags         notes
// @Accept       json
// @Produce      json
// @Param        request  body  createNoteRequest  true  "Заметка"
// @Success      201      {object}  common.Response{data=NoteResponse} "Заметка создана"
// @Failure      400      {object}  common.Response                    "Некорректное тело запроса"
// @Failure      401      {object}  common.Response                    "Не авторизован"
// @Failure      500      {object}  common.Response                    "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/notes [post]
func (h *Handler) CreateNote(c *echo.Context) error {
	authCtx, err := common.AuthFromContext(c)
	if err != nil {
		return common.InternalServerError(err)
	}

	var req createNoteRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return common.BadRequestError(errors.New("invalid request body"))
	}

	if req.Name == "" {
		return common.BadRequestError(errNoteNameIsEmpty)
	}

	if utf8.RuneCountInString(req.Name) > maxNoteNameLen {
		return common.BadRequestError(errNoteNameIsTooLong)
	}

	if req.FileIDs == nil {
		req.FileIDs = []uuid.UUID{}
	}

	note, err := h.service.CreateNote(c.Request().Context(), authCtx.UserID, req.Name, req.Text, req.FileIDs)
	if err != nil {
		return common.InternalServerError(err)
	}

	return c.JSON(http.StatusCreated, common.Response{Data: NoteResponse{
		ID:        note.ID,
		Name:      note.Name,
		FileIDs:   note.FileIDs,
		Text:      note.Text,
		CreatedAt: note.CreatedAt,
		UserID:    note.UserID,
	}})
}
