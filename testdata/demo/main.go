package main

import (
	"fmt"
	"log"

	"github.com/FasdAR/cedra"
)

func main() {
	opts := cedra.Options{Dir: "./relData"}
	client, err := cedra.Open(opts)

	if err != nil {
		log.Fatal(err)
	}

	/*if err := client.Sync(context.Background()); err != nil {
		log.Printf("Sync: %v", err)
	}*/

	results, err := client.Lookup([]string{"discord", "telegram.org"}, cedra.Domains, cedra.SourceAll)
	if err != nil {
		log.Fatal(err)
	}
	for _, result := range results {
		fmt.Printf("%s: %v\n", result.Service, result.Values)
	}
}

/*
go run "$tmp/main.go" "$tmp/snapshots"
   ls -lh "$tmp/snapshots"
*/
