package whatsapp

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

var (
	formiOnce   sync.Once
	formiUrl    string
	formiApiKey string

	httpClient = &http.Client{Timeout: 10 * time.Second}
)

func cargarConfig() {
	formiOnce.Do(func() {
		formiApiKey = strings.TrimSpace(os.Getenv("FORMI_API_KEY"))
		formiUrl = strings.TrimRight(strings.TrimSpace(os.Getenv("FORMI_URL")), "/")
		if formiUrl == "" {
			formiUrl = "https://integraciones.formi.ec"
		}
	})
}

func buscarEvento(app core.App, evento string) (*core.Record, error) {
	return app.FindFirstRecordByFilter(
		"configuracion_mensajes",
		"evento={:evento} && activo=true",
		dbx.Params{"evento": evento},
	)
}

// CheckEvento indica si el evento tiene un mensaje de WhatsApp activo.
// Si no hay registro devuelve false sin loguear; otros errores se loguean.
func CheckEvento(app core.App, evento string) bool {
	record, err := buscarEvento(app, evento)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			app.Logger().Error("WhatsApp: error buscando configuración del evento", "evento", evento, "error", err.Error())
		}
		return false
	}
	return record != nil
}

// NormalizarTelefonoEC convierte un celular ecuatoriano (09XXXXXXXX, con o sin
// espacios/guiones, o ya con +593) al formato +5939XXXXXXXX. ok=false si no es válido.
func NormalizarTelefonoEC(telefono string) (string, bool) {
	var b strings.Builder
	for _, r := range telefono {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	switch {
	case len(d) == 10 && strings.HasPrefix(d, "09"):
		return "+593" + d[1:], true
	case len(d) == 12 && strings.HasPrefix(d, "5939"):
		return "+" + d, true
	}
	return "", false
}

// SendWhatsApp envía la plantilla configurada para el evento. Nunca hace panic:
// cualquier error se loguea y también se devuelve.
func SendWhatsApp(app core.App, to string, evento string, variables map[string]string, variablesBotones map[string]string) error {
	err := enviar(app, to, evento, variables, variablesBotones)
	if err != nil {
		app.Logger().Error("WhatsApp: no se pudo enviar el mensaje", "evento", evento, "destino", to, "error", err.Error())
	}
	return err
}

func enviar(app core.App, to string, evento string, variables map[string]string, variablesBotones map[string]string) error {
	cargarConfig()
	if formiApiKey == "" {
		return fmt.Errorf("falta la variable de entorno FORMI_API_KEY")
	}

	eventoRecord, err := buscarEvento(app, evento)
	if err != nil {
		return fmt.Errorf("buscando configuración del evento: %w", err)
	}

	body, err := json.Marshal(map[string]any{
		"destino":          to,
		"plantilla":        eventoRecord.GetString("plantilla"),
		"idioma":           "es",
		"variables":        variables,
		"variablesBotones": variablesBotones,
	})
	if err != nil {
		return fmt.Errorf("armando el body: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, formiUrl+"/api/whatsapp/mensajes", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creando la petición: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", formiApiKey)

	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("llamando a Formi: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		respuesta, _ := io.ReadAll(io.LimitReader(res.Body, 1000))
		return fmt.Errorf("Formi respondió %d: %s", res.StatusCode, strings.TrimSpace(string(respuesta)))
	}
	return nil
}
