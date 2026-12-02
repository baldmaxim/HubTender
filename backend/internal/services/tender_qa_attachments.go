package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Вложения: лимит файла и очистка имени.

const (
	// QAMaxAttachmentBytes — предел размера файла вложения.
	QAMaxAttachmentBytes = 15 << 20
	qaMaxFileNameRunes   = 200
	qaFallbackFileName   = "file"
)

// QASanitizeFileName оставляет последний компонент пути (и «/», и «\»), убирает
// управляющие символы и режет имя до 200 символов.
func QASanitizeFileName(raw string) string {
	name := strings.ReplaceAll(strings.ToValidUTF8(raw, ""), `\`, "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ' ' || r == ' ' || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "." || name == ".." || name == "/" {
		name = ""
	}
	if utf8.RuneCountInString(name) > qaMaxFileNameRunes {
		name = string([]rune(name)[:qaMaxFileNameRunes])
	}
	if name == "" {
		return qaFallbackFileName
	}
	return name
}

// QADetectMime определяет тип по содержимому (без параметров вроде charset).
func QADetectMime(data []byte) string {
	m := http.DetectContentType(data)
	if i := strings.IndexByte(m, ';'); i >= 0 {
		m = strings.TrimSpace(m[:i])
	}
	return m
}

// QAUploadInput — загрузка вложения.
type QAUploadInput struct {
	OwnerType  string
	OwnerID    string
	IsExternal bool
	FileName   string
	Data       []byte
}

// UploadAttachment сохраняет вложение к вопросу, ответу, уточнению или строке импорта.
func (s *TenderQAService) UploadAttachment(ctx context.Context, sess *QASession, in QAUploadInput) (*repository.QAAttachmentMeta, error) {
	if !repository.QAAttachmentOwnerTypes[in.OwnerType] {
		return nil, qaValidation("Поле owner_type: question, answer, clarification или import_row")
	}
	if !repository.IsQAUUID(in.OwnerID) {
		return nil, qaValidation("Поле owner_id: ожидается UUID")
	}
	if (in.OwnerType == "answer" || in.OwnerType == "import_row") && !sess.Actor.IsCoordinator {
		return nil, QAForbiddenError("Вложения к ответам и строкам импорта добавляет координатор")
	}
	if len(in.Data) == 0 {
		return nil, qaValidation("Файл пустой")
	}
	if len(in.Data) > QAMaxAttachmentBytes {
		return nil, repository.NewQAError(repository.QACodeTooLarge, "Файл больше 15 МБ")
	}
	sum := sha256.Sum256(in.Data)
	var authorize func(authorID *string, status string) error
	if in.OwnerType == "question" {
		userID, coord := sess.Actor.UserID, sess.Actor.IsCoordinator
		authorize = func(authorID *string, status string) error {
			if e := QAQuestionAttachmentUpload(status, QARelation{
				IsCoordinator: coord, IsAuthor: authorID != nil && *authorID == userID,
			}); e != nil {
				return e
			}
			return nil
		}
	}
	return s.repo.CreateAttachment(ctx, sess.TenderNumber, sess.Actor.UserID, repository.QAAttachmentInput{
		OwnerType:         in.OwnerType,
		OwnerID:           strings.ToLower(in.OwnerID),
		FileName:          QASanitizeFileName(in.FileName),
		Mime:              QADetectMime(in.Data),
		SHA256:            hex.EncodeToString(sum[:]),
		Content:           in.Data,
		IsExternal:        in.IsExternal && in.OwnerType == "question",
		Origin:            "upload",
		AuthorizeQuestion: authorize,
	})
}

// DownloadAttachment отдаёт вложение с байтами; чужого тендера или нет — QA_NOT_FOUND.
func (s *TenderQAService) DownloadAttachment(ctx context.Context, sess *QASession, id string) (*repository.QAAttachmentFile, error) {
	f, err := s.repo.GetAttachment(ctx, sess.TenderNumber, id)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Вложение не найдено")
	}
	return f, nil
}

// QAQuestionAttachmentUpload — можно ли добавить вложение к вопросу: координатор — всегда,
// кроме снятого; автор — пока на вопрос нет ответа (QAEditableStatuses).
func QAQuestionAttachmentUpload(status string, rel QARelation) *repository.QAError {
	if status == repository.QAStatusWithdrawn {
		return qaStateErr("Снятый вопрос не редактируется")
	}
	if rel.IsCoordinator {
		return nil
	}
	if !rel.IsAuthor {
		return QAForbiddenError("Добавить вложение к вопросу может автор или координатор")
	}
	if !repository.IsQAEditableStatus(status) {
		return qaStateErr("Вложения к вопросу с ответом не меняются")
	}
	return nil
}

// DeleteAttachment удаляет вложение (автор вложения или координатор; вложение вопроса
// автор удаляет, пока на вопрос нет ответа).
func (s *TenderQAService) DeleteAttachment(ctx context.Context, sess *QASession, id string) error {
	found, err := s.repo.DeleteAttachment(ctx, sess.TenderNumber, id, sess.Actor.UserID, func(t repository.QAAttachmentTarget) error {
		if sess.Actor.IsCoordinator {
			return nil
		}
		if t.CreatedBy != sess.Actor.UserID {
			return QAForbiddenError("Удалить вложение может автор или координатор")
		}
		if t.OwnerType == "question" && !repository.IsQAEditableStatus(t.QuestionStatus) {
			return qaStateErr("Вложения к вопросу с ответом не меняются")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return repository.NewQAError(repository.QACodeNotFound, "Вложение не найдено")
	}
	return nil
}
