//nolint:wrapcheck
package graphs

import (
	"context"
	"net/http"
	"time"
	"uuid"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

type Service interface {
	Entities(ctx context.Context, userID uuid.UUID) ([]domain.GraphEntity, error)
	Facts(ctx context.Context, userID uuid.UUID) ([]domain.GraphFact, error)
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

type entityResponse struct {
	UUID    uuid.UUID `json:"uuid"`
	Name    string    `json:"name"`
	Summary string    `json:"summary"`
}

type factResponse struct {
	UUID      uuid.UUID  `json:"uuid"`
	Source    uuid.UUID  `json:"source"`
	Target    uuid.UUID  `json:"target"`
	Name      string     `json:"name"`
	Fact      string     `json:"fact"`
	ExpiredAt *time.Time `json:"expiredAt"`
	InvalidAt *time.Time `json:"invalidAt"`
}

// Entities отдаёт сущности графа пользователя (materialized view из graphiti-дельт)
// @Summary      Сущности графа
// @Description  Возвращает все сущности пользователя из materialized graph view
// @Tags         graph
// @Produce      json
// @Success      200  {object}  common.Response{data=[]entityResponse} "Сущности пользователя"
// @Failure      401  {object}  common.Response                      "Не авторизован"
// @Failure      500  {object}  common.Response                      "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/graphs/entities [get]
func (h *Handler) Entities(eCtx *echo.Context) error {
	authCtx, err := common.AuthFromContext(eCtx)
	if err != nil {
		return common.InternalServerError(err)
	}

	entities, err := h.service.Entities(eCtx.Request().Context(), authCtx.UserID)
	if err != nil {
		return common.InternalServerError(err)
	}

	resp := make([]entityResponse, 0, len(entities))
	for _, entity := range entities {
		resp = append(resp, entityResponse{
			UUID:    entity.UUID,
			Name:    entity.Name,
			Summary: entity.Summary,
		})
	}

	return eCtx.JSON(http.StatusOK, common.Response{Data: resp})
}

// Facts отдаёт факты графа пользователя; expiredAt/invalidAt помечают погашенные рёбра
// @Summary      Факты графа
// @Description  Возвращает все факты (рёбра) графа пользователя из materialized graph view
// @Tags         graph
// @Produce      json
// @Success      200  {object}  common.Response{data=[]factResponse} "Факты пользователя"
// @Failure      401  {object}  common.Response                    "Не авторизован"
// @Failure      500  {object}  common.Response                    "Внутренняя ошибка сервера"
// @Security     BearerAuth
// @Router       /api/v1/graphs/facts [get]
func (h *Handler) Facts(eCtx *echo.Context) error {
	authCtx, err := common.AuthFromContext(eCtx)
	if err != nil {
		return common.InternalServerError(err)
	}

	facts, err := h.service.Facts(eCtx.Request().Context(), authCtx.UserID)
	if err != nil {
		return common.InternalServerError(err)
	}

	resp := make([]factResponse, 0, len(facts))
	for _, fact := range facts {
		resp = append(resp, factResponse{
			UUID:      fact.UUID,
			Source:    fact.Source,
			Target:    fact.Target,
			Name:      fact.Name,
			Fact:      fact.Fact,
			ExpiredAt: fact.ExpiredAt,
			InvalidAt: fact.InvalidAt,
		})
	}

	return eCtx.JSON(http.StatusOK, common.Response{Data: resp})
}
