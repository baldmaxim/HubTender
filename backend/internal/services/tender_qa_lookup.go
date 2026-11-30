package services

import (
	"context"

	"github.com/su10/hubtender/backend/internal/repository"
)

// RegistryAnchor — якорь из строки перечня. Доступ — как у участника (403 без него).
func (s *TenderQAService) RegistryAnchor(ctx context.Context, p QAPrincipal, registryID string) (*repository.QAAnchor, error) {
	if _, err := s.participant(ctx, p); err != nil {
		return nil, err
	}
	return s.repo.RegistryAnchor(ctx, registryID)
}

// Users — участники раздела для выбора ответственного.
func (s *TenderQAService) Users(ctx context.Context, sess *QASession) ([]repository.QAUser, error) {
	rows, err := s.repo.ActiveUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.QAUser, 0, len(rows))
	for _, u := range rows {
		if DecideQAActor(u.ID, u.RoleCode, u.AllowedPages).IsParticipant {
			out = append(out, u.QAUser)
		}
	}
	return out, nil
}

// Positions — позиции заказчика последней версии тендера для выбора в вопросе.
func (s *TenderQAService) Positions(ctx context.Context, sess *QASession, query string) ([]repository.QAPosition, error) {
	return s.repo.SearchPositions(ctx, sess.TenderNumber, QACleanText(query))
}
