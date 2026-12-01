package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

// Ручной ввод ответа заказчика: запись как у импорта, но без источника
// (tender_qa_answer_sources пуста — по этому признаку «внесён вручную»).

// ManualAnswerStatusAllowed — вопрос принимает ручной ответ: исходящий, не закрытый и не снятый.
func ManualAnswerStatusAllowed(direction, status string) *QAError {
	if direction != QADirectionOutgoing {
		return NewQAError(QACodeValidation, "Ответ заказчика вносится только к исходящему вопросу")
	}
	if status == QAStatusClosed || status == QAStatusWithdrawn {
		return NewQAError(QACodeValidation, "Ответ нельзя внести: вопрос закрыт или снят")
	}
	return nil
}

// AddManualAnswer вносит ответ к вопросу: ответ, связь следующей версией, статус → answered
// (из draft/review/ready/sent/partial), row_version+1, запись журнала — одной транзакцией
// под блокировкой тендера (версии ответов считаются max+1, как у импорта).
func (r *TenderQARepo) AddManualAnswer(ctx context.Context, tenderNumber, questionID, userID, text string) (*QAAnswer, error) {
	if !IsQAUUID(questionID) {
		return nil, NewQAError(QACodeNotFound, "Вопрос не найден")
	}
	var out *QAAnswer
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
			return err
		}
		facts, err := lockQuestion(ctx, tx, tenderNumber, questionID)
		if err != nil {
			return err
		}
		if e := ManualAnswerStatusAllowed(facts.Q.Direction, facts.Q.Status); e != nil {
			return e
		}
		var answerID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.tender_qa_answers
				(tender_number, text, text_hash, kind, answer_date, received_at, confirmed_at, confirmed_by)
			VALUES ($1, $2, $3, 'full', (now() AT TIME ZONE 'Europe/Moscow')::date, now(), now(), NULLIF($4, '')::uuid)
			RETURNING id::text`,
			tenderNumber, text, qamatch.TextHash(text), userID).Scan(&answerID); err != nil {
			return fmt.Errorf("tenderQA.AddManualAnswer insert: %w", err)
		}
		if _, err := linkQuestionAnswer(ctx, tx, answerID, questionID); err != nil {
			return err
		}
		next, err := advanceManualAnswerStatus(ctx, tx, userID, questionID, facts.Q.Status)
		if err != nil {
			return err
		}
		if next == facts.Q.Status { // статус не менялся (уже answered) — версию записи всё равно двигаем
			if _, err := tx.Exec(ctx, `
				UPDATE public.tender_qa_questions
				SET row_version = row_version + 1, updated_at = now(), updated_by = NULLIF($2, '')::uuid
				WHERE id = $1::uuid`, questionID, userID); err != nil {
				return fmt.Errorf("tenderQA.AddManualAnswer touch: %w", err)
			}
		}
		if err := qaAudit(ctx, tx, tenderNumber, "question", questionID, "answer.manual", userID, map[string]any{
			"answer_id": answerID, "from": facts.Q.Status, "to": next,
		}); err != nil {
			return err
		}
		answers, err := cardAnswers(ctx, tx, tenderNumber, questionID)
		if err != nil {
			return err
		}
		for i := range answers {
			if answers[i].ID == answerID {
				out = &answers[i]
			}
		}
		if out == nil {
			return fmt.Errorf("tenderQA.AddManualAnswer: ответ %s не найден после вставки", answerID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// advanceManualAnswerStatus: ответ пришёл — значит вопрос был задан, поэтому draft/review тоже → answered.
// Переиспользует advanceQuestionStatus (UPDATE + row_version+1): для непосланных вопросов он
// вызывается как для ready, остальная логика (answered не меняется) общая.
func advanceManualAnswerStatus(ctx context.Context, tx pgx.Tx, userID, questionID, current string) (string, error) {
	effective := current
	if current == QAStatusDraft || current == QAStatusReview {
		effective = QAStatusReady
	}
	return advanceQuestionStatus(ctx, tx, userID, questionID, "full", effective)
}
