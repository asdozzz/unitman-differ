package server

import (
	"net/http"
	"strings"
)

var messages = map[string]map[string]string{
	"en": {
		"error.internal":                  "internal server error",
		"error.notFound":                  "not found",
		"error.missingProject":            "missing project",
		"error.missingProjectOrPath":      "missing project or path",
		"error.notRegularFile":            "not a regular file",
		"error.notInlineImage":            "not an inline image",
		"error.notRegularFileOrDirectory": "not a regular file or directory",
		"error.missingQuery":              "missing query",
		"error.notGitRepository":          "not a git repository",
		"error.fileNoChanges":             "file has no changes",
		"error.unsafePath":                "unsafe path",
		"error.invalidPath":               "invalid path",
		"error.wrongFileType":             "wrong file type",
	},
	"ru": {
		"error.internal":                  "внутренняя ошибка сервера",
		"error.notFound":                  "не найдено",
		"error.missingProject":            "не указан проект",
		"error.missingProjectOrPath":      "не указаны проект или путь",
		"error.notRegularFile":            "не обычный файл",
		"error.notInlineImage":            "не встроенное изображение",
		"error.notRegularFileOrDirectory": "не файл и не папка",
		"error.missingQuery":              "не указан поисковый запрос",
		"error.notGitRepository":          "не git-репозиторий",
		"error.fileNoChanges":             "файл не изменён",
		"error.unsafePath":                "небезопасный путь",
		"error.invalidPath":               "недопустимый путь",
		"error.wrongFileType":             "неподходящий тип файла",
	},
}

func requestLang(r *http.Request) string {
	header := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept-Language")))
	if strings.HasPrefix(header, "ru") {
		return "ru"
	}
	return "en"
}

func translate(r *http.Request, key string) string {
	lang := requestLang(r)
	if msg, ok := messages[lang][key]; ok {
		return msg
	}
	return messages["en"][key]
}

func writeMessage(w http.ResponseWriter, r *http.Request, status int, key string) {
	writeError(w, status, translate(r, key))
}
