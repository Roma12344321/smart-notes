//nolint:wrapcheck,varnamelen
package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"unicode/utf8"
	"uuid"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

const (
	uploadFormField = "file"
	maxFileNameLen  = 255
	sniffLen        = 512
)

var (
	errFileMissingOrTooLarge = errors.New("file is missing or exceeds the size limit")
	errFileNameIsEmpty       = errors.New("file name is empty")
	errFileNameIsTooLong     = errors.New("file name is too long")
)

type Service interface {
	Upload(
		ctx context.Context,
		userID uuid.UUID,
		filename string,
		size int64,
		mimeType string,
		reader io.Reader,
	) (uuid.UUID, error)
}

type Handler struct {
	service Service
	maxSize int64
}

func New(cfg *config.Config, service Service) *Handler {
	return &Handler{service: service, maxSize: cfg.Files.MaxUploadSize}
}

type UploadResponse struct {
	FileID string `json:"fileID"`
}

// Upload загружает файл в объектное хранилище
// @Summary      Загрузка файла
// @Description  Принимает multipart/form-data с полем file и сохраняет файл со статусом pending
// @Tags         files
// @Accept       multipart/form-data
// @Produce      json
// @Param        file  formData  file  true  "Файл для загрузки"
// @Success      201   {object}  common.Response{data=UploadResponse} "Файл загружен"
// @Failure      400   {object}  common.Response                     "Файл отсутствует, слишком большой или пустое имя"
// @Failure      401   {object}  common.Response                     "Не авторизован"
// @Failure      500   {object}  common.Response                     "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/files [post]
func (h *Handler) Upload(c *echo.Context) error {
	authCtx, err := common.AuthFromContext(c)
	if err != nil {
		return common.InternalServerError(err)
	}

	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, h.maxSize)

	fileHeader, err := c.FormFile(uploadFormField)
	if err != nil {
		return common.BadRequestError(errFileMissingOrTooLarge)
	}

	fileName, err := validFileName(fileHeader.Filename)
	if err != nil {
		return common.BadRequestError(err)
	}

	file, err := fileHeader.Open()
	if err != nil {
		return common.InternalServerError(err)
	}
	defer file.Close() //nolint:errcheck

	content, mimeType, err := sniffedReader(file)
	if err != nil {
		return common.InternalServerError(err)
	}

	fileID, err := h.service.Upload(
		c.Request().Context(),
		authCtx.UserID,
		fileName,
		fileHeader.Size,
		mimeType,
		content,
	)
	if err != nil {
		return common.InternalServerError(err)
	}

	return c.JSON(http.StatusCreated, common.Response{Data: UploadResponse{FileID: fileID.String()}})
}

func validFileName(name string) (string, error) {
	fileName := filepath.Base(name)
	if fileName == "" || fileName == "." || fileName == string(filepath.Separator) {
		return "", errFileNameIsEmpty
	}

	if utf8.RuneCountInString(fileName) > maxFileNameLen {
		return "", errFileNameIsTooLong
	}

	return fileName, nil
}

func sniffedReader(file io.Reader) (io.Reader, string, error) {
	sniff := make([]byte, sniffLen)
	n, err := io.ReadFull(file, sniff)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, "", err
	}

	return io.MultiReader(bytes.NewReader(sniff[:n]), file), http.DetectContentType(sniff[:n]), nil
}
