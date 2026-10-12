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
	ListNotes(ctx context.Context, userID uuid.UUID) ([]domain.Note, error)
	UpdateNote(ctx context.Context, userID, noteID uuid.UUID, name, text string) (domain.Note, error)
	DeleteNote(ctx context.Context, userID, noteID uuid.UUID) error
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

type labelResponse struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

type NoteResponse struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name"`
	FileIDs     []uuid.UUID       `json:"fileIDs"`
	Files       []domain.NoteFile `json:"files"`
	Text        string            `json:"text"`
	Labels      []labelResponse   `json:"labels"`
	GraphStatus string            `json:"graphStatus"`
	CreatedAt   time.Time         `json:"createdAt"`
	UserID      uuid.UUID         `json:"userID"`
}

func newNoteResponse(note domain.Note) NoteResponse {
	resp := NoteResponse{
		ID:          note.ID,
		Name:        note.Name,
		FileIDs:     note.FileIDs,
		Files:       note.Files,
		Text:        note.Text,
		Labels:      make([]labelResponse, 0, len(note.Labels)),
		GraphStatus: string(note.GraphStatus),
		CreatedAt:   note.CreatedAt,
		UserID:      note.UserID,
	}
	for _, label := range note.Labels {
		resp.Labels = append(resp.Labels, labelResponse{Name: label.Name, Summary: label.Summary})
	}

	return resp
}

// CreateNote создаёт заметку и публикует событие в Kafka
// @Summary      Создание заметки
// @Description  Сохраняет заметку, привязывает загруженные файлы и публикует событие CreateNote
// @Tags         notes
// @Accept       json
// @Produce      json
// @Param        request  body  createNoteRequest  true  "Заметка"
// @Success      200      {object}  common.Response{data=NoteResponse} "Заметка создана"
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

	return c.JSON(http.StatusOK, common.Response{Data: newNoteResponse(note)})
}

// ListNotes отдаёт заметки пользователя с лейблами и статусом обработки графом
// @Summary      Список заметок
// @Description  Возвращает все заметки пользователя (новые первыми) с лейблами и graphStatus
// @Tags         notes
// @Produce      json
// @Success      200  {object}  common.Response{data=[]NoteResponse} "Заметки пользователя"
// @Failure      401  {object}  common.Response                    "Не авторизован"
// @Failure      500  {object}  common.Response                    "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/notes [get]
func (h *Handler) ListNotes(c *echo.Context) error {
	authCtx, err := common.AuthFromContext(c)
	if err != nil {
		return common.InternalServerError(err)
	}

	notes, err := h.service.ListNotes(c.Request().Context(), authCtx.UserID)
	if err != nil {
		return common.InternalServerError(err)
	}

	resp := make([]NoteResponse, 0, len(notes))
	for _, note := range notes {
		resp = append(resp, newNoteResponse(note))
	}

	return c.JSON(http.StatusOK, common.Response{Data: resp})
}

type updateNoteRequest struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// UpdateNote обновляет заметку и отправляет её на переобработку в граф
// @Summary      Обновление заметки
// @Description  Обновляет имя/текст заметки, сбрасывает graphStatus и переобрабатывает в графе
// @Tags         notes
// @Accept       json
// @Produce      json
// @Param        noteID   path      string             true  "ID заметки"
// @Param        request  body      updateNoteRequest  true  "Заметка"
// @Success      200      {object}  common.Response{data=NoteResponse} "Заметка обновлена"
// @Failure      400      {object}  common.Response                    "Некорректный запрос"
// @Failure      401      {object}  common.Response                    "Не авторизован"
// @Failure      404      {object}  common.Response                    "Заметка не найдена"
// @Failure      500      {object}  common.Response                    "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/notes/{noteID} [patch]
func (h *Handler) UpdateNote(c *echo.Context) error {
	authCtx, err := common.AuthFromContext(c)
	if err != nil {
		return common.InternalServerError(err)
	}

	noteID, err := uuid.Parse(c.Param("noteID"))
	if err != nil {
		return common.BadRequestError(errors.New("invalid noteID"))
	}

	var req updateNoteRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return common.BadRequestError(errors.New("invalid request body"))
	}

	if req.Name == "" {
		return common.BadRequestError(errNoteNameIsEmpty)
	}

	if utf8.RuneCountInString(req.Name) > maxNoteNameLen {
		return common.BadRequestError(errNoteNameIsTooLong)
	}

	note, err := h.service.UpdateNote(c.Request().Context(), authCtx.UserID, noteID, req.Name, req.Text)
	if errors.Is(err, domain.ErrNoteNotFound) {
		return common.BadRequestError(err)
	}
	if err != nil {
		return common.InternalServerError(err)
	}

	return c.JSON(http.StatusOK, common.Response{Data: newNoteResponse(note)})
}

// DeleteNote мягко удаляет заметку (deleted_at)
// @Summary      Удаление заметки
// @Description  Помечает заметку удалённой; из ленты пропадает
// @Tags         notes
// @Produce      json
// @Param        noteID  path      string           true  "ID заметки"
// @Success      200     {object}  common.Response  "Заметка удалена"
// @Failure      400     {object}  common.Response  "Некорректный запрос"
// @Failure      401     {object}  common.Response  "Не а��торизован"
// @Failure      404     {object}  common.Response  "Заметка не найдена"
// @Failure      500     {object}  common.Response  "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/notes/{noteID} [delete]
func (h *Handler) DeleteNote(c *echo.Context) error {
	authCtx, err := common.AuthFromContext(c)
	if err != nil {
		return common.InternalServerError(err)
	}

	noteID, err := uuid.Parse(c.Param("noteID"))
	if err != nil {
		return common.BadRequestError(errors.New("invalid noteID"))
	}

	err = h.service.DeleteNote(c.Request().Context(), authCtx.UserID, noteID)
	if errors.Is(err, domain.ErrNoteNotFound) {
		return common.BadRequestError(err)
	}
	if err != nil {
		return common.InternalServerError(err)
	}

	return c.JSON(http.StatusOK, common.Response{})
}
