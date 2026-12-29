package form

import (
	"strings"

	"github.com/TonkaGo/TonkaGoCore/i18n"
)

// builtinMessages are the default texts per language ({n} = limit).
var builtinMessages = map[string]map[string]string{
	"de": {
		"file_type": "Dieser Dateityp ist nicht erlaubt. Erlaubt: {n}.", "file_size": "Die Datei ist zu gross (max. {n}).", "file_count": "Höchstens {n} Dateien.", "file_invalid": "Die Datei ist beschädigt oder ungültig.", "file_again": "Bitte die Datei erneut auswählen.",
		"required": "Bitte ausfüllen.", "email": "Bitte eine gültige E-Mail-Adresse angeben.",
		"url": "Bitte eine gültige Webadresse (https://…) angeben.", "tel": "Bitte eine gültige Telefonnummer angeben.",
		"number": "Bitte eine Zahl angeben.", "date": "Bitte ein gültiges Datum angeben.",
		"min_len": "Mindestens {n} Zeichen.", "max_len": "Höchstens {n} Zeichen.",
		"same_as": "Die Eingaben stimmen nicht überein.", "min_date": "Frühestens {n}.", "max_date": "Spätestens {n}.", "min": "Mindestens {n}.", "max": "Höchstens {n}.", "pattern": "Bitte das Format beachten.",
		"choice": "Bitte eine gültige Auswahl treffen.", "invalid": "Ungültige Eingabe.",
		"spam":                "Die Nachricht wurde als Spam erkannt. Bitte Links entfernen.",
		"too_fast":            "Das ging etwas schnell. Bitte das Formular erneut absenden.",
		"captcha":             "Die Sicherheitsprüfung ist fehlgeschlagen. Bitte erneut versuchen.",
		"captcha_unavailable": "Die Sicherheitsprüfung ist zurzeit nicht verfügbar.",
		"js":                  "Bitte JavaScript aktivieren, um das Formular zu senden.",
		"submit":              "Senden", "choose": "Bitte wählen …", "yes": "Ja", "no": "Nein",
		"field": "Feld", "value": "Wert", "invalid_summary": "Bitte die markierten Felder prüfen.", "failed": "Die Anfrage konnte nicht verarbeitet werden. Bitte später erneut versuchen.", "flow_expired": "Die Sitzung ist abgelaufen. Bitte von vorne beginnen.",
	},
	"en": {
		"file_type": "This file type is not allowed. Allowed: {n}.", "file_size": "The file is too large (max. {n}).", "file_count": "At most {n} files.", "file_invalid": "The file is damaged or invalid.", "file_again": "Please choose the file again.",
		"required": "Please fill in this field.", "email": "Please enter a valid e-mail address.",
		"url": "Please enter a valid web address (https://…).", "tel": "Please enter a valid phone number.",
		"number": "Please enter a number.", "date": "Please enter a valid date.",
		"min_len": "At least {n} characters.", "max_len": "At most {n} characters.",
		"same_as": "The entries do not match.", "min_date": "Not before {n}.", "max_date": "Not after {n}.", "min": "At least {n}.", "max": "At most {n}.", "pattern": "Please match the requested format.",
		"choice": "Please choose a valid option.", "invalid": "Invalid input.",
		"spam":                "The message was classified as spam. Please remove links.",
		"too_fast":            "That was a bit quick. Please submit the form again.",
		"captcha":             "The security check failed. Please try again.",
		"captcha_unavailable": "The security check is currently unavailable.",
		"js":                  "Please enable JavaScript to send the form.",
		"submit":              "Send", "choose": "Please choose …", "yes": "Yes", "no": "No",
		"field": "Field", "value": "Value", "invalid_summary": "Please check the highlighted fields.", "failed": "Your request could not be processed. Please try again later.", "flow_expired": "Your session has expired. Please start again.",
	},
	"fr": {
		"file_type": "Ce type de fichier n'est pas autorisé. Autorisés : {n}.", "file_size": "Le fichier est trop volumineux (max. {n}).", "file_count": "Au plus {n} fichiers.", "file_invalid": "Le fichier est endommagé ou invalide.", "file_again": "Veuillez sélectionner le fichier à nouveau.",
		"required": "Veuillez remplir ce champ.", "email": "Veuillez saisir une adresse e-mail valide.",
		"url": "Veuillez saisir une adresse web valide (https://…).", "tel": "Veuillez saisir un numéro de téléphone valide.",
		"number": "Veuillez saisir un nombre.", "date": "Veuillez saisir une date valide.",
		"min_len": "Au moins {n} caractères.", "max_len": "Au plus {n} caractères.",
		"same_as": "Les saisies ne correspondent pas.", "min_date": "Pas avant le {n}.", "max_date": "Pas après le {n}.", "min": "Au moins {n}.", "max": "Au plus {n}.", "pattern": "Veuillez respecter le format demandé.",
		"choice": "Veuillez choisir une option valide.", "invalid": "Saisie invalide.",
		"spam":                "Le message a été identifié comme spam. Veuillez retirer les liens.",
		"too_fast":            "C'était un peu rapide. Veuillez renvoyer le formulaire.",
		"captcha":             "La vérification de sécurité a échoué. Veuillez réessayer.",
		"captcha_unavailable": "La vérification de sécurité est momentanément indisponible.",
		"js":                  "Veuillez activer JavaScript pour envoyer le formulaire.",
		"submit":              "Envoyer", "choose": "Veuillez choisir …", "yes": "Oui", "no": "Non",
		"field": "Champ", "value": "Valeur", "invalid_summary": "Veuillez vérifier les champs signalés.", "failed": "Votre demande n'a pas pu être traitée. Veuillez réessayer plus tard.", "flow_expired": "La session a expiré. Veuillez recommencer.",
	},
	"it": {
		"file_type": "Questo tipo di file non è consentito. Consentiti: {n}.", "file_size": "Il file è troppo grande (max {n}).", "file_count": "Al massimo {n} file.", "file_invalid": "Il file è danneggiato o non valido.", "file_again": "Selezionare di nuovo il file.",
		"required": "Compilare questo campo.", "email": "Inserire un indirizzo e-mail valido.",
		"url": "Inserire un indirizzo web valido (https://…).", "tel": "Inserire un numero di telefono valido.",
		"number": "Inserire un numero.", "date": "Inserire una data valida.",
		"min_len": "Almeno {n} caratteri.", "max_len": "Al massimo {n} caratteri.",
		"same_as": "I valori non coincidono.", "min_date": "Non prima del {n}.", "max_date": "Non dopo il {n}.", "min": "Almeno {n}.", "max": "Al massimo {n}.", "pattern": "Rispettare il formato richiesto.",
		"choice": "Scegliere un'opzione valida.", "invalid": "Valore non valido.",
		"spam":                "Il messaggio è stato riconosciuto come spam. Rimuovere i link.",
		"too_fast":            "È stato un po' veloce. Inviare di nuovo il modulo.",
		"captcha":             "Il controllo di sicurezza non è riuscito. Riprovare.",
		"captcha_unavailable": "Il controllo di sicurezza non è al momento disponibile.",
		"js":                  "Attivare JavaScript per inviare il modulo.",
		"submit":              "Invia", "choose": "Scegliere …", "yes": "Sì", "no": "No",
		"field": "Campo", "value": "Valore", "invalid_summary": "Controllare i campi evidenziati.", "failed": "La richiesta non ha potuto essere elaborata. Riprovare più tardi.", "flow_expired": "La sessione è scaduta. Ricominciare dall'inizio.",
	},
	"es": {
		"file_type": "Este tipo de archivo no está permitido. Permitidos: {n}.", "file_size": "El archivo es demasiado grande (máx. {n}).", "file_count": "Como máximo {n} archivos.", "file_invalid": "El archivo está dañado o no es válido.", "file_again": "Vuelva a seleccionar el archivo.",
		"required": "Rellene este campo.", "email": "Introduzca una dirección de correo válida.",
		"url": "Introduzca una dirección web válida (https://…).", "tel": "Introduzca un número de teléfono válido.",
		"number": "Introduzca un número.", "date": "Introduzca una fecha válida.",
		"min_len": "Al menos {n} caracteres.", "max_len": "Como máximo {n} caracteres.",
		"same_as": "Los valores no coinciden.", "min_date": "No antes del {n}.", "max_date": "No después del {n}.", "min": "Al menos {n}.", "max": "Como máximo {n}.", "pattern": "Respete el formato solicitado.",
		"choice": "Elija una opción válida.", "invalid": "Entrada no válida.",
		"spam":                "El mensaje se ha clasificado como spam. Elimine los enlaces.",
		"too_fast":            "Ha sido un poco rápido. Envíe el formulario de nuevo.",
		"captcha":             "La comprobación de seguridad ha fallado. Inténtelo de nuevo.",
		"captcha_unavailable": "La comprobación de seguridad no está disponible en este momento.",
		"js":                  "Active JavaScript para enviar el formulario.",
		"submit":              "Enviar", "choose": "Elija …", "yes": "Sí", "no": "No",
		"field": "Campo", "value": "Valor", "invalid_summary": "Revise los campos marcados.", "failed": "No se pudo procesar la solicitud. Inténtelo de nuevo más tarde.", "flow_expired": "La sesión ha caducado. Vuelva a empezar.",
	},
}

// Locale is the language of a request plus the site translation
// lookup (key → text, "" when missing).
type Locale struct {
	Language  string
	Translate func(key string) string
	// TranslateIn looks up a key in one translation domain, for forms
	// with their own domain (Definition.TranslationDomain).
	TranslateIn func(domain, key string) string
}

// Localize returns the locale that translates in the domain of this form.
// Handle, Validate and the Render methods call it themselves.
func (d *Definition) Localize(locale Locale) Locale {
	if d.domain == "" || locale.TranslateIn == nil {
		return locale
	}
	site, in := locale.Translate, locale.TranslateIn
	locale.TranslateIn = nil
	locale.Translate = func(key string) string {
		// A registered text without a translation equals its key. An
		// existing site translation still applies then.
		if text := in(d.domain, key); text != "" && text != key {
			return text
		}
		if site == nil {
			return ""
		}
		return site(key)
	}
	return locale
}

// T translates a text that may be a translation key; unknown keys stay
// as written.
func (l Locale) T(text string) string {
	if text == "" || l.Translate == nil {
		return text
	}
	if translated := l.Translate(text); translated != "" {
		return translated
	}
	return text
}

// Translate returns a built-in, overridden or site-translated text.
// Site translations "form.<code>" (e.g. form.required) replace the
// built-in texts for all forms.
func (d *Definition) Translate(code string, locale Locale) string {
	return d.message(nil, d.Localize(locale), code)
}

func (d *Definition) message(field *Field, locale Locale, code string, args ...string) string {
	text := ""
	if field != nil && field.messages != nil && field.messages[code] != "" {
		text = locale.T(field.messages[code])
	}
	if text == "" && d.messages != nil && d.messages[code] != "" {
		text = locale.T(d.messages[code])
	}
	if text == "" && locale.Translate != nil {
		text = locale.Translate("form." + code)
	}
	if text == "" {
		text = builtinMessages[baseLanguage(locale.Language)][code]
	}
	if text == "" {
		text = builtinMessages["en"][code]
	}
	if len(args) > 0 {
		text = i18n.Format(text, map[string]any{"n": args[0]})
	}
	return text
}

func baseLanguage(language string) string {
	language = strings.ToLower(strings.TrimSpace(language))
	base, _, _ := strings.Cut(strings.ReplaceAll(language, "_", "-"), "-")
	if _, ok := builtinMessages[base]; ok {
		return base
	}
	return "en"
}
