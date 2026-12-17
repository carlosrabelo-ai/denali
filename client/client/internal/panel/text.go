package panel

import (
	"os"
	"strings"
)

var english = map[string]string{
	"lead":          "Connect this workstation to the Denali print server.",
	"server":        "Server",
	"user":          "Account",
	"password":      "Password",
	"password_note": "The password is used only to verify your account and is never saved.",
	"connect":       "Connect",
	"cancel":        "Cancel",
	"status":        "Print status",
	"close":         "Close",
	"online":        "Connected to server",
	"signed_in":     "Signed in as",
	"station":       "Open release station",
	"leave":         "Sign out",
	"quit":          "Quit",
	"missing":       "Enter both the server address and account name.",
	"failed":        "Could not connect to the print server.",
	"server_down":   "The print server did not answer.",
	"held.blocked":  "Printing is paused because this account is blocked.",
	"held.quota":    "Printing is paused because the page quota was reached.",
	"held.disabled": "Printing is paused because this account is disabled.",
	"held.missing":  "Printing is paused because the account was not found in the directory.",
	"held.unsynced": "Printing is paused until the directory is synchronized.",
	"held.other":    "A print job is held and waiting to be released.",
	"prints":        "Recent prints",
	"pages":         "Pages used",
	"limit":         "Quota limit",
	"none":          "No limit",
	"empty":         "No prints recorded yet.",
	"period.day":    "Day",
	"period.week":   "Week",
	"period.month":  "Month",
}

var portuguese = map[string]string{
	"lead":          "Conecte esta estação ao servidor de impressão Denali.",
	"server":        "Servidor",
	"user":          "Conta",
	"password":      "Senha",
	"password_note": "A senha é usada apenas para validar sua conta e nunca é salva.",
	"connect":       "Conectar",
	"cancel":        "Cancelar",
	"status":        "Status de impressão",
	"close":         "Fechar",
	"online":        "Conectado ao servidor",
	"signed_in":     "Conectado como",
	"station":       "Abrir estação de liberação",
	"leave":         "Sair",
	"quit":          "Encerrar",
	"missing":       "Informe o endereço do servidor e o nome da conta.",
	"failed":        "Não foi possível conectar ao servidor de impressão.",
	"server_down":   "O servidor de impressão não respondeu.",
	"held.blocked":  "Impressão retida porque esta conta está bloqueada.",
	"held.quota":    "Impressão retida porque a cota de páginas foi atingida.",
	"held.disabled": "Impressão retida porque esta conta está desativada.",
	"held.missing":  "Impressão retida porque a conta não foi encontrada no diretório.",
	"held.unsynced": "Impressão retida até que o diretório seja sincronizado.",
	"held.other":    "Um trabalho de impressão está retido aguardando liberação.",
	"prints":        "Impressões recentes",
	"pages":         "Páginas usadas",
	"limit":         "Limite da cota",
	"none":          "Sem limite",
	"empty":         "Nenhuma impressão registrada ainda.",
	"period.day":    "Dia",
	"period.week":   "Semana",
	"period.month":  "Mês",
}

func isPortuguese() bool {
	lang := strings.ToLower(strings.TrimSpace(os.Getenv("LANG")))
	return strings.HasPrefix(lang, "pt")
}

func phrase(key string) string {
	if isPortuguese() {
		if text, ok := portuguese[key]; ok {
			return text
		}
	}
	if text, ok := english[key]; ok {
		return text
	}
	return key
}

func heldPhrase(reason string) string {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "blocked":
		return phrase("held.blocked")
	case "quota":
		return phrase("held.quota")
	case "disabled":
		return phrase("held.disabled")
	case "missing":
		return phrase("held.missing")
	case "unsynced":
		return phrase("held.unsynced")
	default:
		return phrase("held.other")
	}
}

func periodName(period string) string {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "day":
		return phrase("period.day")
	case "week":
		return phrase("period.week")
	default:
		return phrase("period.month")
	}
}
