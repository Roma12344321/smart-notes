//nolint:wrapcheck,varnamelen
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/domain"
	authService "github.com/800-lbs/smart-notes/internal/service/auth"
	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

var (
	errUsernameOrPasswordIsEmpty        = errors.New("username or password is empty")
	errUsernameOrEmailOrPasswordIsEmpty = errors.New("username or email or password is empty")
	errInvalidEmail                     = errors.New("invalid email")
	errInitDataIsEmpty                  = errors.New("initData is empty")
)

type Service interface {
	Login(ctx context.Context, username, password string) (string, error)
	LoginByTelegram(ctx context.Context, initData string) (authService.TelegramLoginResult, error)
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
		return common.BadRequestError(errUsernameOrPasswordIsEmpty)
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
		return common.BadRequestError(errUsernameOrEmailOrPasswordIsEmpty)
	}

	if len(email) < 3 || len(email) > 254 {
		return common.BadRequestError(errInvalidEmail)
	}

	if !emailRegex.MatchString(email) {
		return common.BadRequestError(errInvalidEmail)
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

type TelegramUserResponse struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	FirstName string  `json:"firstName,omitempty"`
	PhotoURL  string  `json:"photoUrl,omitempty"`
	Email     *string `json:"email,omitempty"`
}

type TelegramLoginResponse struct {
	Token string               `json:"token"`
	User  TelegramUserResponse `json:"user"`
}

type telegramLoginRequest struct {
	InitData string `json:"initData"`
}

// Telegram выполняет вход пользователя по initData мини-аппа
// @Summary      Вход через Telegram
// @Description  Аутентификация по подписанному initData Telegram WebApp
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        initData  body      telegramLoginRequest  true  "initData мини-аппа"
// @Success      200       {object}  common.Response{data=TelegramLoginResponse} "Успешный вход"
// @Failure      400       {object}  common.Response                             "Пустой initData"
// @Failure      401       {object}  common.Response                             "Невалидная подпись initData"
// @Failure      500       {object}  common.Response                             "Внутренняя ошибка сервера"
// @Router       /api/v1/auth/telegram [post]
func (h *Handler) Telegram(c *echo.Context) error {
	initData := c.FormValue("initData")

	if initData == "" {
		var req telegramLoginRequest
		if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
			return common.BadRequestError(err)
		}

		initData = req.InitData
	}

	if initData == "" {
		return common.BadRequestError(errInitDataIsEmpty)
	}

	result, err := h.service.LoginByTelegram(c.Request().Context(), initData)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInitData) || errors.Is(err, domain.ErrInitDataExpired) ||
			errors.Is(err, domain.ErrInitDataNoUser) || errors.Is(err, domain.ErrInitDataNoHash) ||
			errors.Is(err, domain.ErrTelegramNoUserID) {
			return common.UnauthorizedError(err)
		}

		return common.InternalServerError(err)
	}

	response := TelegramLoginResponse{
		Token: result.Token,
		User: TelegramUserResponse{
			ID:        result.User.ID.String(),
			Username:  result.User.Username,
			Email:     result.User.Email,
			FirstName: result.TelegramUser.FirstName,
			PhotoURL:  result.TelegramUser.PhotoURL,
		},
	}

	return c.JSON(http.StatusOK, common.Response{Data: response})
}
