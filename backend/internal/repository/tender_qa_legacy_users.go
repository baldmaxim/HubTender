package repository

import (
	"context"
	"fmt"
)

// LegacyCandidateUsers — кандидаты для привязки ответственного при переносе старых таблиц:
// все одобренные пользователи, в том числе с отключённым доступом (бывшие сотрудники).
func (r *TenderQARepo) LegacyCandidateUsers(ctx context.Context) ([]QAUser, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, full_name
		FROM public.users
		WHERE access_status = 'approved'
		ORDER BY full_name, id`)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.LegacyCandidateUsers: %w", err)
	}
	defer rows.Close()
	out := []QAUser{}
	for rows.Next() {
		var u QAUser
		if err := rows.Scan(&u.ID, &u.FullName); err != nil {
			return nil, fmt.Errorf("tenderQA.LegacyCandidateUsers scan: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
