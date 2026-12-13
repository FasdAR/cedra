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

	/*
		values, err := client.Lookup("telegram", cedra.CIDR6, cedra.SourceAll)
		if err == nil {
			for _, item := range values {
				fmt.Printf("\"%s\",\n", item)
			}
		}*/

	sevices, err := client.SourceTypes(cedra.SourceIPList)
	for _, item := range sevices {
		fmt.Printf("%s\n", item)
	}
}

/*
go run "$tmp/main.go" "$tmp/snapshots"
   ls -lh "$tmp/snapshots"
*/
