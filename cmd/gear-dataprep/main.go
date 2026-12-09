package main

import (
	"os"

	"github.com/ZhijieGears/calendar"
	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/quantity"

	"github.com/ZhijieGears/dataprep"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "dataprep", Version: version, Manifest: dataprep.Manifest, Open: dataprep.Open,
		Needs: map[string][]byte{"quantity": quantity.Manifest, "calendar": calendar.Manifest},
	}, os.Args[1:], os.Stdout, os.Stderr))
}
