// Metamer Website: the same tracker, in your browser.
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"

	"metamer-dashboard/tracker"
	"metamer-dashboard/web"
)

func main() {
	l, err := net.Listen("tcp", tracker.Address)
	if err != nil {
		// Most likely the desktop window is open and already serving it.
		if r, e := http.Get(tracker.URL + "api/state"); e == nil && r.StatusCode == 200 {
			openBrowser()
			return
		}
		fail(err)
	}
	dir, err := tracker.DataDir()
	if err != nil {
		fail(err)
	}
	store, err := tracker.Open(dir)
	if err != nil {
		fail(err)
	}
	fmt.Println("Metamer tracker is running at " + tracker.URL)
	fmt.Println("Only this computer can open it.")
	fmt.Println("Close this window to stop it.")
	openBrowser()
	fail(http.Serve(l, tracker.LocalOnly(tracker.Handler(store, web.Files))))
}

func openBrowser() {
	if os.Getenv("METAMER_NO_BROWSER") != "" {
		return
	}
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", tracker.URL).Start()
	case "darwin":
		exec.Command("open", tracker.URL).Start()
	default:
		exec.Command("xdg-open", tracker.URL).Start()
	}
}

func fail(err error) {
	fmt.Println("The tracker could not start:", err)
	fmt.Println("Press Enter to close.")
	fmt.Scanln()
	os.Exit(1)
}
