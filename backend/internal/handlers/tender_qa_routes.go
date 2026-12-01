package handlers

import "github.com/go-chi/chi/v5"

// Register подключает маршруты «Вопросов и уточнений» в аутентифицированную
// группу. {number} — номер тендера без версии (URL-декодируется, btrim); он должен
// быть в перечне или среди расчётных тендеров, иначе 404 QA_NOT_FOUND.
// Пакеты, импорт ответов и перенос из Google Таблиц добавляются рядом.
func (h *TenderQAHandler) Register(r chi.Router) {
	r.Get("/api/v1/tender-registry/{id}/qa-anchor", h.RegistryAnchor)

	const base = "/api/v1/tender-qa/{number}"
	r.Get(base+"/me", h.Me)
	r.Get(base+"/users", h.Users)
	r.Get(base+"/positions", h.Positions)

	r.Get(base+"/questions", h.ListQuestions)
	r.Post(base+"/questions", h.CreateQuestion)
	r.Get(base+"/questions/{qid}", h.GetQuestion)
	r.Patch(base+"/questions/{qid}", h.PatchQuestion())
	r.Post(base+"/questions/{qid}/actions", h.QuestionAction())
	r.Post(base+"/questions/{qid}/versions", h.NewQuestionVersion())
	r.Patch(base+"/questions/{qid}/decision", h.UpdateDecision())
	r.Post(base+"/questions/{qid}/answers", h.AddManualAnswer)

	r.Get(base+"/clarifications", h.ListClarifications)
	r.Post(base+"/clarifications", h.CreateClarification)
	r.Patch(base+"/clarifications/{cid}", h.UpdateClarification)
	r.Delete(base+"/clarifications/{cid}", h.DeleteClarification)
	r.Put(base+"/clarifications/{cid}/links", h.ReplaceClarificationLinks)
	r.Post(base+"/clarifications/{cid}/question", h.CreateQuestionFromClarification)

	r.Get(base+"/form", h.DownloadFullForm)

	r.Get(base+"/packages", h.ListPackages)
	r.Get(base+"/packages/candidates", h.PackageCandidates)
	r.Post(base+"/packages", h.FormPackage)
	r.Get(base+"/packages/{pid}", h.GetPackage)
	r.Get(base+"/packages/{pid}/file", h.DownloadPackageFile)
	r.Post(base+"/packages/{pid}/send", h.SendPackage)
	r.Post(base+"/packages/{pid}/cancel", h.CancelPackage)

	r.Post(base+"/imports/xlsx", h.UploadImportXlsx)
	r.Post(base+"/imports/email", h.CreateImportEmail)
	r.Get(base+"/imports", h.ListImports)
	r.Get(base+"/imports/{sid}", h.GetImport)
	r.Post(base+"/imports/{sid}/parse", h.ParseImport)
	r.Patch(base+"/imports/{sid}/rows/{rowId}", h.PatchImportRow)
	r.Post(base+"/imports/{sid}/confirm", h.ConfirmImportRows)

	r.Post(base+"/legacy/preview", h.LegacyPreview)
	r.Post(base+"/legacy/apply", h.LegacyApply)

	r.Post(base+"/attachments", h.UploadAttachment)
	r.Get(base+"/attachments/{aid}", h.DownloadAttachment)
	r.Delete(base+"/attachments/{aid}", h.DeleteAttachment)
}
