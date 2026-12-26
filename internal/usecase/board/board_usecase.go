package board

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	// Для водителей — лента доски.
	ListAds(ctx context.Context, f entity.BoardFilter) ([]*entity.BoardAd, error)
	GetAd(ctx context.Context, id uuid.UUID) (*entity.BoardAd, error)

	// Подбор выгодного маршрута: прямой груз против цепочки с догрузом.
	FindRoutes(ctx context.Context, p RouteParams) (*RouteResult, error)

	// Для userbot — добавление распознанного объявления.
	CreateAd(ctx context.Context, a *entity.BoardAd) error

	// Каналы (админка).
	ListChannels(ctx context.Context, onlyActive bool) ([]*entity.BoardChannel, error)
	AddChannel(ctx context.Context, channel, title string) (*entity.BoardChannel, error)
	SetChannelActive(ctx context.Context, id uuid.UUID, active bool) error
	DeleteChannel(ctx context.Context, id uuid.UUID) error
}

type useCase struct {
	repo repository.BoardRepository
}

func New(repo repository.BoardRepository) UseCase {
	return &useCase{repo: repo}
}

func (uc *useCase) ListAds(ctx context.Context, f entity.BoardFilter) ([]*entity.BoardAd, error) {
	return uc.repo.ListAds(ctx, f)
}

func (uc *useCase) GetAd(ctx context.Context, id uuid.UUID) (*entity.BoardAd, error) {
	return uc.repo.GetAd(ctx, id)
}

func (uc *useCase) CreateAd(ctx context.Context, a *entity.BoardAd) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	// тип по умолчанию — cargo, если userbot не определил
	if a.Kind != entity.BoardKindCargo && a.Kind != entity.BoardKindTruck {
		a.Kind = entity.BoardKindCargo
	}
	// Слова из админки точнее разбора бота: он знает только прежние кузова.
	if code := entity.VehicleInText(a.OriginalText); code != "" {
		a.VehicleType = code
	}
	return uc.repo.CreateAd(ctx, a)
}

func (uc *useCase) ListChannels(ctx context.Context, onlyActive bool) ([]*entity.BoardChannel, error) {
	return uc.repo.ListChannels(ctx, onlyActive)
}

func (uc *useCase) AddChannel(ctx context.Context, channel, title string) (*entity.BoardChannel, error) {
	return uc.repo.AddChannel(ctx, channel, title)
}

func (uc *useCase) SetChannelActive(ctx context.Context, id uuid.UUID, active bool) error {
	return uc.repo.SetChannelActive(ctx, id, active)
}

func (uc *useCase) DeleteChannel(ctx context.Context, id uuid.UUID) error {
	return uc.repo.DeleteChannel(ctx, id)
}
