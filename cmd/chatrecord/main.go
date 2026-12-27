// chatrecord adds pages of the project chat, its threads and the list of
// threads to the private record, and can
// apply a first pass that says what to hold back. It approves nothing.
//
//	go run ./cmd/chatrecord -data <data folder> [-draft draft.json] page.json ...
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"metamer-dashboard/tracker"
)

func main() {
	log.SetFlags(0)
	data := flag.String("data", "data", "the tracker's data folder")
	draft := flag.String("draft", "", "a first pass to apply")
	flag.Parse()
	s, err := tracker.Open(*data)
	if err != nil {
		log.Fatal(err)
	}
	var all []*tracker.ChatPage
	for _, name := range flag.Args() {
		b, err := os.ReadFile(name)
		if err != nil {
			log.Fatal(err)
		}
		page, err := tracker.ReadChatPage(b)
		if err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		all = append(all, page)
	}
	if len(all) > 0 {
		added, edited, err := s.AddChat(all...)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%d messages added, %d edited since the last copy\n", added, edited)
	}
	if *draft != "" {
		b, err := os.ReadFile(*draft)
		if err != nil {
			log.Fatal(err)
		}
		var d tracker.ChatDraft
		if err := json.Unmarshal(b, &d); err != nil {
			log.Fatal(err)
		}
		if err := s.DraftChat(d); err != nil {
			log.Fatal(err)
		}
		fmt.Println("First pass applied. Nothing is approved until the owner approves it.")
	}
}
