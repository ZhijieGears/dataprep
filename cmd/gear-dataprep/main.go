package main

import (
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/dataprep"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "dataprep", Version: version, Manifest: dataprep.Manifest, Open: dataprep.Open,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
