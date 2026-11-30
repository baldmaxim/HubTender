package services

import (
	"context"
	"fmt"

	"github.com/su10/hubtender/backend/internal/access"
	"github.com/su10/hubtender/backend/internal/repository"
)

// «Вопросы и уточнения»: правила доступа (§0 и §9 docs/TENDER_QA.md).
// Персональных прав на тендер нет: участник — роль-обход либо страница /tenders
// в allowed_pages; координатор — участник с одной из ролей QACoordinatorRoles.

// QACoordinatorRoles — роли координатора: privilegedRoleCodes (timeline.go) + ведущий инженер.
var QACoordinatorRoles = map[string]bool{
	"administrator":      true,
	"developer":          true,
	"director":           true,
	"general_director":   true,
	"senior_group":       true,
	"veduschiy_inzhener": true,
}

// qaParticipantBypassRoles — роли, которым фронт открывает все страницы без allowed_pages.
var qaParticipantBypassRoles = map[string]bool{
	"administrator": true,
	"director":      true,
	"developer":     true,
}

// Раздел открыт тем, кто работает с тендером: «Перечень тендеров» или «Позиции заказчика».
var qaParticipantPages = []string{"/tenders", "/positions"}

// QAPrincipal — вызывающий. Delegated=true для токенов OAuth/MCP (их к разделу не пускаем).
type QAPrincipal struct {
	UserID    string
	Delegated bool
}

// QAActor — решение о доступе вызывающего.
type QAActor struct {
	UserID        string
	Role          string
	IsParticipant bool
	IsCoordinator bool
}

// DecideQAActor — чистое решение по роли и allowed_pages (jsonb-массив путей).
func DecideQAActor(userID, role string, allowedPages []byte) QAActor {
	a := QAActor{UserID: userID, Role: role}
	a.IsParticipant = qaParticipantBypassRoles[role]
	if !a.IsParticipant {
		pages := access.GetAllowedPages(role, allowedPages)
		for _, p := range qaParticipantPages {
			if access.HasAccess(pages, p) {
				a.IsParticipant = true
				break
			}
		}
	}
	a.IsCoordinator = a.IsParticipant && QACoordinatorRoles[role]
	return a
}

// QAForbiddenError — 403 QA_FORBIDDEN.
func QAForbiddenError(message string) *repository.QAError {
	if message == "" {
		message = "Нет доступа к разделу «Вопросы и уточнения»"
	}
	return repository.NewQAError(repository.QACodeForbidden, message)
}

// TenderQAService — бизнес-логика «Вопросов и уточнений».
type TenderQAService struct {
	repo *repository.TenderQARepo
}

// NewTenderQAService creates a TenderQAService.
func NewTenderQAService(repo *repository.TenderQARepo) *TenderQAService {
	return &TenderQAService{repo: repo}
}

// QASession — проверенный доступ к тендеру (по номеру, без версии).
type QASession struct {
	TenderNumber string
	Actor        QAActor
}

// actor определяет права вызывающего; токены OAuth/MCP и неизвестные учётки — 403.
func (s *TenderQAService) actor(ctx context.Context, p QAPrincipal) (QAActor, error) {
	if p.Delegated || p.UserID == "" {
		return QAActor{}, QAForbiddenError("")
	}
	facts, ok, err := s.repo.UserFacts(ctx, p.UserID)
	if err != nil {
		return QAActor{}, fmt.Errorf("tenderQA.actor: %w", err)
	}
	if !ok {
		return QAActor{}, QAForbiddenError("")
	}
	return DecideQAActor(p.UserID, facts.RoleCode, facts.AllowedPages), nil
}

// participant — как actor, но не участник → 403.
func (s *TenderQAService) participant(ctx context.Context, p QAPrincipal) (QAActor, error) {
	a, err := s.actor(ctx, p)
	if err != nil {
		return a, err
	}
	if !a.IsParticipant {
		return a, QAForbiddenError("")
	}
	return a, nil
}

// Open проверяет доступ (403) и номер тендера (404): номер должен быть в перечне
// или среди расчётных тендеров. Расчётный тендер не обязателен.
func (s *TenderQAService) Open(ctx context.Context, p QAPrincipal, tenderNumber string) (*QASession, error) {
	a, err := s.participant(ctx, p)
	if err != nil {
		return nil, err
	}
	num, err := s.repo.ResolveTenderNumber(ctx, tenderNumber)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.Open: %w", err)
	}
	if num == "" {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Тендер не найден")
	}
	return &QASession{TenderNumber: num, Actor: a}, nil
}

// QAMe — ответ GET …/qa/me.
type QAMe struct {
	IsParticipant bool   `json:"is_participant"`
	IsCoordinator bool   `json:"is_coordinator"`
	UserID        string `json:"user_id"`
}

// Me возвращает права вызывающего. Не участник получает флаги false (без 403 и
// без обращения к тендеру); участник — только если номер тендера существует.
func (s *TenderQAService) Me(ctx context.Context, p QAPrincipal, tenderNumber string) (*QAMe, error) {
	a, err := s.actor(ctx, p)
	if err != nil {
		return nil, err
	}
	if !a.IsParticipant {
		return &QAMe{UserID: a.UserID}, nil
	}
	if _, err := s.Open(ctx, p, tenderNumber); err != nil {
		return nil, err
	}
	return &QAMe{IsParticipant: true, IsCoordinator: a.IsCoordinator, UserID: a.UserID}, nil
}

// requireCoordinator — 403, если сессия не координаторская.
func (sess *QASession) requireCoordinator() error {
	if !sess.Actor.IsCoordinator {
		return QAForbiddenError("Действие доступно только координатору")
	}
	return nil
}
