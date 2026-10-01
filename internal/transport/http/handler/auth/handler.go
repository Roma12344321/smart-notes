//nolint:wrapcheck,varnamelen,exhaustruct_v5
package auth

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

type Service interface {
	Login(ctx context.Context, username, password string) (string, error)
	Registration(ctx context.Context, username, email, password string) error
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

type LoginResponse struct {
	Token string `json:"token"`
}

// Login выполняет вход пользователя и возвращает JWT токен
// @Summary      Вход в систему
// @Description  Аутентификация по логину и паролю
// @Tags         auth
// @Accept       x-www-form-urlencoded
// @Produce      json
// @Param        username  formData  string  true  "Имя пользователя"  example(johndoe)
// @Param        password  formData  string  true  "Пароль"            example(secret123)
// @Success      200       {object}  common.Response{data=LoginResponse} "Успешный вход"
// @Failure      400       {object}  common.Response                     "Пустой логин или пароль"
// @Failure      401       {object}  common.Response                     "Неверный логин или пароль"
// @Failure      500       {object}  common.Response                     "Внутренняя ошибка сервера"
// @Router       /api/v1/auth/login [post]
func (h *Handler) Login(c *echo.Context) error {
	username := c.FormValue("username")
	password := c.FormValue("password")

	if username == "" || password == "" {
		return common.BadRequestError(errors.New("username or password is empty"))
	}

	token, err := h.service.Login(c.Request().Context(), username, password)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return common.UnauthorizedError(err)
		}

		return common.InternalServerError(err)
	}

	return c.JSON(http.StatusOK, common.Response{Data: LoginResponse{Token: token}})
}

//nolint:lll
var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$`)

// Registration регистрирует нового пользователя
// @Summary      Регистрация пользователя
// @Description  Создание новой учетной записи
// @Tags         auth
// @Accept       x-www-form-urlencoded
// @Produce      json
// @Param        username  formData  string  true  "Имя пользователя"  example(johndoe)
// @Param        email     formData  string  true  "Электронная почта" example(john@example.com)
// @Param        password  formData  string  true  "Пароль"            example(secret123)
// @Success      200       {object}  common.Response{data=string}        "Успешная регистрация"
// @Failure      400       {object}  common.Response                     "Невалидный email или пустые поля"
// @Failure      409       {object}  common.Response                     "Пользователь уже существует"
// @Failure      500       {object}  common.Response                     "Внутренняя ошибка сервера"
// @Router       /api/v1/auth/registration [post]
func (h *Handler) Registration(c *echo.Context) error {
	username := c.FormValue("username")
	email := c.FormValue("email")
	password := c.FormValue("password")

	if username == "" || email == "" || password == "" {
		return common.BadRequestError(errors.New("username or email or password is empty"))
	}

	if len(email) < 3 || len(email) > 254 {
		return common.BadRequestError(errors.New("invalid email"))
	}

	if !emailRegex.MatchString(email) {
		return common.BadRequestError(errors.New("invalid email"))
	}

	err := h.service.Registration(c.Request().Context(), username, strings.ToLower(strings.TrimSpace(email)), password)
	if err != nil {
		if errors.Is(err, domain.ErrUserAlreadyExists) {
			return common.ConflictError(err)
		}

		return common.InternalServerError(err)
	}

	return c.JSON(http.StatusOK, common.Response{Data: "Ok"})
}
