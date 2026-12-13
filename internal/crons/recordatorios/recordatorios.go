package recordatorios

import (
	"fmt"
	"pocketbaseCustom/internal/utils/email"
	"pocketbaseCustom/internal/utils/whatsapp"
	"strconv"
	"time"

	"github.com/goodsign/monday"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

func Recordatorios(app core.App, diasRestantes int) {
	objetivo := time.Now().AddDate(0, 0, diasRestantes).Format("2006-01-02")
	pendientes, err := app.FindAllRecords("carnets",
		dbx.NewExp("DATE(reaplicacion) = {:f}", dbx.Params{"f": objetivo}),
	)
	if err != nil {
		fmt.Println(err)
		app.Logger().Error("Error obteniendo datos para recordatorios")
		return
	}
	fmt.Println("Enviando " + strconv.Itoa(len(pendientes)))
	app.Logger().Info("Enviando " + strconv.Itoa(len(pendientes)))

	sendWhastapp := whatsapp.CheckEvento(app, "recordatorio_vacuna")

	for _, item := range pendientes {
		mascota, err := app.FindRecordById("mascotas", item.GetString("mascota"))
		if err != nil {
			app.Logger().Error("Recordatorios: mascota no encontrada", "carnet", item.Id, "error", err.Error())
			continue
		}
		cliente, err := app.FindRecordById("clientes", mascota.GetString("cliente"))
		if err != nil {
			app.Logger().Error("Recordatorios: cliente no encontrado", "mascota", mascota.Id, "error", err.Error())
			continue
		}
		correo := cliente.GetString("correo")
		email.SendEmail(app, []*string{&correo}, "carnet_recordotario", map[string]string{
			"cliente":      cliente.GetString("nombre"),
			"mascota":      mascota.GetString("nombre"),
			"tipo":         item.GetString("tipo"),
			"marca":        item.GetString("marca"),
			"aplicacion":   item.GetDateTime("aplicacion").Time().Format("2006-01-02"),
			"reaplicacion": item.GetDateTime("reaplicacion").Time().Format("2006-01-02"),
			"dias":         strconv.Itoa(diasRestantes),
		})
		if sendWhastapp {
			numero := cliente.GetString("telefono")
			fechaFormateada := monday.Format(
				item.GetDateTime("reaplicacion").Time(),
				"2 de January de 2006",
				monday.LocaleEsES,
			)
			vacuna := ""
			if item.GetString("tipo") == "vacuna" {
				vacuna = item.GetString("nombre") + " marca " + item.GetString("marca")
			} else if item.GetString("tipo") == "desparasitante" {
				vacuna = "desparasitación realizada con " + item.GetString("nombre") + " marca " + item.GetString("marca")
			}
			numeroWhatsapp, ok := whatsapp.NormalizarTelefonoEC(numero)
			switch {
			case vacuna == "":
				app.Logger().Warn("WhatsApp: tipo de carnet sin mensaje", "carnet", item.Id, "tipo", item.GetString("tipo"))
			case !ok:
				app.Logger().Warn("WhatsApp: teléfono inválido, no se envía", "cliente", cliente.Id, "telefono", numero)
			default:
				// SendWhatsApp ya loguea el error; seguimos con el siguiente.
				_ = whatsapp.SendWhatsApp(app, numeroWhatsapp, "recordatorio_vacuna", map[string]string{
					"cliente": cliente.GetString("nombre"),
					"vacuna":  vacuna,
					"mascota": mascota.GetString("nombre"),
					"fecha":   fechaFormateada,
				}, map[string]string{})
			}
		}
	}

}
