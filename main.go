// Metamer Dashboard: the tracker in its own window.
package main

import (
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"metamer-dashboard/tracker"
	"metamer-dashboard/web"
)

func main() {
	var store *tracker.Store
	dir, err := tracker.DataDir()
	if err == nil {
		store, err = tracker.Open(dir)
	}
	failed := err

	var window *application.WebviewWindow
	var handler http.Handler
	if failed == nil {
		handler = tracker.Handler(store, web.Files)
	}
	var app *application.App
	// These two only work in the window: a page cannot fill the screen or
	// open your normal browser by itself there.
	desktop := http.NewServeMux()
	if handler != nil {
		desktop.Handle("/", handler)
	}
	desktop.HandleFunc("POST /app/fullscreen", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("on") == "1" {
			window.Fullscreen()
		} else {
			window.UnFullscreen()
		}
	})
	desktop.HandleFunc("POST /app/open", func(w http.ResponseWriter, r *http.Request) {
		link := r.URL.Query().Get("url")
		if !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, tracker.URL+"preview/") {
			http.Error(w, "that link cannot be opened", http.StatusBadRequest)
			return
		}
		if err := app.Browser.OpenURL(link); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	app = application.New(application.Options{
		Name:        "Metamer Dashboard",
		Description: "Tracker for Project Metamer",
		Assets:      application.AssetOptions{Handler: desktop, DisableLogging: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "project-metamer-dashboard",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
	})
	if failed != nil {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			app.Dialog.Error().SetTitle("Metamer Dashboard").SetMessage("The tracker could not open its data folder.\n\n" + failed.Error()).Show()
			app.Quit()
		})
	} else {
		window = app.Window.NewWithOptions(application.WebviewWindowOptions{
			Title:            "Metamer Dashboard",
			Width:            1280,
			Height:           820,
			MinWidth:         420,
			MinHeight:        560,
			BackgroundColour: application.NewRGB(0x24, 0x1d, 0x20),
			URL:              "/",
		})
		// The website works too while the window is open.
		if l, err := net.Listen("tcp", tracker.Address); err == nil {
			go http.Serve(l, tracker.LocalOnly(handler))
		}
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
