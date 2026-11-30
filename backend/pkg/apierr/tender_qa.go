package apierr

import "net/http"

// TenderQA — ошибка раздела «Вопросы и уточнения». Тело — надмножество:
// плоские поля RFC 7807 (detail, code) для общего клиента и вложенный
// error{code,message}; при конфликте версий добавляется current — актуальная
// запись в том же виде, что отдаёт GET.
func TenderQA(status int, code, message string, current any) *ProblemExtra {
	extras := map[string]any{
		"code":  code,
		"error": map[string]any{"code": code, "message": message},
	}
	if current != nil {
		extras["current"] = current
	}
	return &ProblemExtra{
		Problem: Problem{
			Type:   problemTypeURI(status),
			Title:  http.StatusText(status),
			Status: status,
			Detail: message,
		},
		Extras: extras,
	}
}
